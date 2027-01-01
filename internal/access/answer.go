package access

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var ErrAnswerForbidden = errors.New("answer publication forbidden")

type AnswerPermission struct {
	CourseID     int64
	AssignmentID int64
	MemberID     int64
}

// AuthorizeAnswerWrite takes the account ID from the validated session. Call it
// in the same transaction that publishes the answer, before inserting the row.
func AuthorizeAnswerWrite(ctx context.Context, tx pgx.Tx, accountID, questionID int64) (AnswerPermission, error) {
	if accountID <= 0 || questionID <= 0 {
		return AnswerPermission{}, ErrAnswerForbidden
	}

	var permission AnswerPermission
	err := tx.QueryRow(ctx, `
        SELECT q.course_id, q.assignment_id
        FROM assignment_questions q
        WHERE q.id = $1
        FOR SHARE OF q`, questionID).Scan(&permission.CourseID, &permission.AssignmentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return AnswerPermission{}, ErrAnswerForbidden
	}
	if err != nil {
		return AnswerPermission{}, fmt.Errorf("resolve answer question: %w", err)
	}

	// Lock the live grant through commit. Deleting it to revoke permission
	// either finishes before this check or waits for this answer to commit.
	err = tx.QueryRow(ctx, `
        SELECT m.id
        FROM course_members m
        JOIN accounts a ON a.id = m.account_id
        JOIN assignment_qa_staff g ON g.course_id = m.course_id AND g.member_id = m.id
        WHERE m.account_id = $1 AND m.course_id = $2 AND g.assignment_id = $3
          AND a.active AND m.active AND m.role IN ('teacher', 'ta')
        FOR SHARE OF a, m, g`, accountID, permission.CourseID, permission.AssignmentID).Scan(&permission.MemberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return AnswerPermission{}, ErrAnswerForbidden
	}
	if err != nil {
		return AnswerPermission{}, fmt.Errorf("check assignment answer grant: %w", err)
	}
	return permission, nil
}
