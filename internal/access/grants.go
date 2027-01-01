package access

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var ErrGrantForbidden = errors.New("assignment grant management forbidden")

type GrantDB interface {
	Begin(context.Context) (pgx.Tx, error)
}

type Grants struct{ db GrantDB }

func NewGrants(db GrantDB) *Grants { return &Grants{db: db} }

type Assignment struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

type Assistant struct {
	MemberID             int64   `json:"memberId"`
	Name                 string  `json:"name"`
	GrantedAssignmentIDs []int64 `json:"grantedAssignmentIds"`
}

type GrantSettings struct {
	Assignments []Assignment `json:"assignments"`
	Assistants  []Assistant  `json:"assistants"`
}

func (s *Grants) Settings(ctx context.Context, accountID, courseID int64) (GrantSettings, error) {
	var settings GrantSettings
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := grantManager(ctx, tx, accountID, courseID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
            SELECT a.id, COALESCE(v.title, NULLIF(btrim(a.draft_content->>'title'), ''), '作业 #' || a.id)
            FROM assignments a JOIN assignment_qa_spaces qa ON qa.assignment_id = a.id
            LEFT JOIN assignment_requirement_versions v ON v.id = a.current_requirement_version_id
            WHERE a.course_id = $1 ORDER BY a.id`, courseID)
		if err != nil {
			return err
		}
		settings.Assignments, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Assignment])
		if err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `
            SELECT m.id, a.name, ARRAY(
                SELECT g.assignment_id FROM assignment_qa_staff g
                WHERE g.course_id = m.course_id AND g.member_id = m.id ORDER BY g.assignment_id
            )
            FROM course_members m JOIN accounts a ON a.id = m.account_id
            WHERE m.course_id = $1 AND m.role = 'ta' AND m.active AND a.active
            ORDER BY a.name, m.id`, courseID)
		if err != nil {
			return err
		}
		settings.Assistants, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Assistant])
		return err
	})
	return settings, err
}

func (s *Grants) SetAnswerGrant(ctx context.Context, accountID, courseID, assignmentID, memberID int64, granted bool) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		teacherID, err := grantManager(ctx, tx, accountID, courseID)
		if err != nil {
			return err
		}
		var target int64
		err = tx.QueryRow(ctx, `
            SELECT m.id FROM course_members m JOIN accounts a ON a.id = m.account_id
            JOIN assignments w ON w.course_id = m.course_id
            JOIN assignment_qa_spaces qa ON qa.assignment_id = w.id
            WHERE m.course_id = $1 AND w.id = $2 AND m.id = $3
              AND m.role = 'ta' AND (NOT $4 OR (m.active AND a.active))
            FOR SHARE OF m, a, w, qa`, courseID, assignmentID, memberID, granted).Scan(&target)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrGrantForbidden
		}
		if err != nil {
			return err
		}

		var changed pgconn.CommandTag
		if granted {
			changed, err = tx.Exec(ctx, `
                INSERT INTO assignment_qa_staff (course_id, assignment_id, member_id)
                VALUES ($1, $2, $3) ON CONFLICT (assignment_id, member_id) DO NOTHING`, courseID, assignmentID, target)
		} else {
			changed, err = tx.Exec(ctx, `
                DELETE FROM assignment_qa_staff WHERE course_id = $1 AND assignment_id = $2 AND member_id = $3`,
				courseID, assignmentID, target)
		}
		if err != nil || changed.RowsAffected() == 0 {
			return err
		}
		_, err = tx.Exec(ctx, `
            INSERT INTO assignment_qa_grant_audit (course_id, assignment_id, teacher_member_id, ta_member_id, granted)
            VALUES ($1, $2, $3, $4, $5)`, courseID, assignmentID, teacherID, target, granted)
		return err
	})
}

func grantManager(ctx context.Context, tx pgx.Tx, accountID, courseID int64) (int64, error) {
	var memberID int64
	err := tx.QueryRow(ctx, `
        SELECT m.id FROM course_members m JOIN accounts a ON a.id = m.account_id
        WHERE m.account_id = $1 AND m.course_id = $2
          AND m.role = 'teacher' AND m.can_manage_assignments AND m.active AND a.active
        FOR SHARE OF m, a`, accountID, courseID).Scan(&memberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrGrantForbidden
	}
	return memberID, err
}
