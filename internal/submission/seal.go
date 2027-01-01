package submission

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// sealLocked requires the assignment lock. Recheck the current deadline after
// locking so a concurrent extension cannot seal the assignment early.
func sealLocked(ctx context.Context, tx pgx.Tx, aid int64) (int64, error) {
	tag, err := tx.Exec(ctx, `WITH due AS (
 SELECT sr.id FROM submission_records sr JOIN assignments a ON a.id=sr.assignment_id
 JOIN assignment_requirement_versions v ON v.id=a.current_requirement_version_id
 WHERE sr.assignment_id=$1 AND sr.current_version_id IS NOT NULL AND sr.sealed_version_id IS NULL
 AND v.deadline<=clock_timestamp() ORDER BY sr.id FOR UPDATE OF sr
 ) UPDATE submission_records sr SET sealed_version_id=sr.current_version_id FROM due WHERE sr.id=due.id`, aid)
	return tag.RowsAffected(), err
}

// SealDue runs at startup and periodically. Each assignment commits independently.
// The count is the number of newly sealed submissions, not assignments.
func (s *Service) SealDue(ctx context.Context) (int64, error) {
	rows, err := s.db.Query(ctx, `SELECT a.id FROM assignments a JOIN assignment_requirement_versions v ON v.id=a.current_requirement_version_id
 WHERE v.deadline<=clock_timestamp() AND EXISTS (SELECT 1 FROM submission_records sr WHERE sr.assignment_id=a.id
 AND sr.current_version_id IS NOT NULL AND sr.sealed_version_id IS NULL) ORDER BY a.id`)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return 0, err
	}
	var count int64
	for _, id := range ids {
		var n int64
		err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "SELECT id FROM assignments WHERE id=$1 FOR UPDATE", id); err != nil {
				return err
			}
			var e error
			n, e = sealLocked(ctx, tx, id)
			return e
		})
		if err != nil {
			return count, err
		}
		count += n
	}
	return count, nil
}

// SealedWork stays inside the application. Author IDs are for excluding self-review.
type SealedWork struct{ SubmissionID, AuthorMemberID, WorkVersionID int64 }

// Sealed returns immutable references for the review allocator, never draft uploads.
func (s *Service) Sealed(ctx context.Context, aid int64) ([]SealedWork, error) {
	rows, err := s.db.Query(ctx, `SELECT id,author_member_id,sealed_version_id FROM submission_records
 WHERE assignment_id=$1 AND sealed_version_id IS NOT NULL ORDER BY id`, aid)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[SealedWork])
}
