package identity

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrMemberForbidden = errors.New("course membership management forbidden")
	ErrMemberNotFound  = errors.New("course student not found")
	ErrMemberConflict  = errors.New("course member state conflict")
	ErrMemberInput     = errors.New("invalid student input")
)

type Member struct {
	MemberID         int64  `json:"memberId"`
	Login            string `json:"login"`
	Name             string `json:"name"`
	Role             string `json:"role"`
	CanResetPassword bool   `json:"canResetPassword"`
}

type StudentInput struct {
	Login string `json:"login"`
	Name  string `json:"name"`
}

type Enrollment struct {
	Outcome           string `json:"outcome"`
	MemberID          int64  `json:"memberId"`
	TemporaryPassword string `json:"temporaryPassword,omitempty"`
}

func requireCourseTeacher(ctx context.Context, tx pgx.Tx, actor, course int64) error {
	var memberID int64
	err := tx.QueryRow(ctx, `SELECT m.id FROM course_members m JOIN accounts a ON a.id=m.account_id
        WHERE m.account_id=$1 AND m.course_id=$2 AND m.role='teacher' AND m.active AND a.active
          AND a.activation_state='active' FOR SHARE OF a,m`, actor, course).Scan(&memberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrMemberForbidden
	}
	return err
}

func (s *Service) CourseMembers(ctx context.Context, actor, course int64) ([]Member, error) {
	items := []Member{}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := requireCourseTeacher(ctx, tx, actor, course); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT m.id, a.login, a.name, m.role,
            (m.role='student' AND a.activation_state<>'active' AND a.email_verified_at IS NULL)
            FROM course_members m JOIN accounts a ON a.id=m.account_id
            WHERE m.course_id=$1 AND m.active AND a.active ORDER BY a.login, m.id`, course)
		if err != nil {
			return err
		}
		items, err = pgx.AppendRows(items, rows, pgx.RowToStructByPos[Member])
		return err
	})
	return items, err
}

func normalizeStudent(input StudentInput) (StudentInput, string) {
	input.Login = strings.TrimSpace(input.Login)
	input.Name = strings.TrimSpace(input.Name)
	if input.Login == "" || input.Name == "" {
		return StudentInput{}, "MISSING_FIELD"
	}
	if !utf8.ValidString(input.Login) || !utf8.ValidString(input.Name) ||
		strings.ContainsAny(input.Login, "\x00\r\n\t") || strings.ContainsRune(input.Name, 0) {
		return StudentInput{}, "INVALID_ROW"
	}
	return input, ""
}

func (s *Service) EnrollStudent(ctx context.Context, actor, course int64, input StudentInput) (Enrollment, error) {
	input, reason := normalizeStudent(input)
	if reason != "" {
		return Enrollment{}, ErrMemberInput
	}
	var result Enrollment
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := requireCourseTeacher(ctx, tx, actor, course); err != nil {
			return err
		}
		var err error
		result, err = enrollStudent(ctx, tx, course, input)
		return err
	})
	if err != nil {
		return Enrollment{}, err
	}
	return result, nil
}

func enrollStudent(ctx context.Context, tx pgx.Tx, course int64, input StudentInput) (Enrollment, error) {
	var accountID int64
	var name string
	var active bool
	findAccount := func() error {
		return tx.QueryRow(ctx, `SELECT id,name,active FROM accounts WHERE login=$1 FOR UPDATE`, input.Login).
			Scan(&accountID, &name, &active)
	}
	err := findAccount()
	if errors.Is(err, pgx.ErrNoRows) {
		password, hash, credentialErr := temporaryCredential()
		if credentialErr != nil {
			return Enrollment{}, credentialErr
		}
		err = tx.QueryRow(ctx, `INSERT INTO accounts(login,name,password_hash) VALUES ($1,$2,$3)
            ON CONFLICT (login) DO NOTHING RETURNING id`, input.Login, input.Name, hash).Scan(&accountID)
		if err == nil {
			var result Enrollment
			err = tx.QueryRow(ctx, `INSERT INTO course_members(course_id,account_id,role) VALUES ($1,$2,'student')
                RETURNING id`, course, accountID).Scan(&result.MemberID)
			result.Outcome, result.TemporaryPassword = "created", password
			return result, err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return Enrollment{}, err
		}
		err = findAccount()
	}
	if err != nil {
		return Enrollment{}, err
	}
	if name != input.Name || !active {
		return Enrollment{}, ErrMemberConflict
	}

	var result Enrollment
	var role string
	var memberActive bool
	err = tx.QueryRow(ctx, `SELECT id, role, active FROM course_members
        WHERE course_id=$1 AND account_id=$2 FOR UPDATE`, course, accountID).
		Scan(&result.MemberID, &role, &memberActive)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		result.Outcome = "linked"
		err = tx.QueryRow(ctx, `INSERT INTO course_members(course_id,account_id,role) VALUES ($1,$2,'student')
            RETURNING id`, course, accountID).Scan(&result.MemberID)
	case err != nil:
		return Enrollment{}, err
	case role != "student":
		return Enrollment{}, ErrMemberConflict
	case memberActive:
		result.Outcome = "existing"
	default:
		result.Outcome = "linked"
		_, err = tx.Exec(ctx, `UPDATE course_members SET active=true WHERE id=$1`, result.MemberID)
	}
	return result, err
}

func (s *Service) RemoveStudent(ctx context.Context, actor, course, memberID int64) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := requireCourseTeacher(ctx, tx, actor, course); err != nil {
			return err
		}
		changed, err := tx.Exec(ctx, `UPDATE course_members SET active=false WHERE course_id=$1 AND id=$2 AND role='student'`,
			course, memberID)
		if err == nil && changed.RowsAffected() == 0 {
			return ErrMemberNotFound
		}
		return err
	})
}

func (s *Service) ResetTemporaryPassword(ctx context.Context, actor, course, memberID int64) (string, error) {
	// Compute the new hash outside the lock. Eligibility is always checked in
	// the transaction and the plaintext is returned only after commit.
	password, hash, err := temporaryCredential()
	if err != nil {
		return "", err
	}
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := requireCourseTeacher(ctx, tx, actor, course); err != nil {
			return err
		}
		var accountID int64
		var eligible bool
		err := tx.QueryRow(ctx, `SELECT a.id, a.activation_state<>'active' AND a.email_verified_at IS NULL
            FROM accounts a JOIN course_members m ON m.account_id=a.id
            WHERE m.course_id=$1 AND m.id=$2 AND m.role='student' AND m.active AND a.active
            FOR UPDATE OF a,m`, course, memberID).Scan(&accountID, &eligible)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrMemberNotFound
		}
		if err != nil {
			return err
		}
		if !eligible {
			return ErrMemberConflict
		}
		if _, err := tx.Exec(ctx, `UPDATE accounts SET password_hash=$2, must_change=true, activation_state='must_change'
            WHERE id=$1`, accountID, hash); err != nil {
			return err
		}
		now := s.now()
		if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=$2
            WHERE account_id=$1 AND revoked_at IS NULL`, accountID, now); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE email_verifications SET invalidated_at=$2
            WHERE account_id=$1 AND consumed_at IS NULL AND invalidated_at IS NULL`, accountID, now)
		return err
	})
	if err != nil {
		return "", err
	}
	return password, nil
}

func temporaryCredential() (string, string, error) {
	password := rand.Text()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return password, string(hash), err
}
