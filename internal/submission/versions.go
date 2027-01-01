package submission

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

func (r rule) checkDeadline(at time.Time) error {
	if !at.Before(r.deadline) {
		return late
	}
	return nil
}

// appendWork runs only under the assignment lock. A late upload must not create
// a submission or supersede the last valid version, even if staging began earlier.
func appendWork(ctx context.Context, tx pgx.Tx, r rule, sid int64, base int, key, ext, object string, out *Receipt) error {
	var current int
	var sealed bool
	err := tx.QueryRow(ctx, `SELECT sr.id,coalesce(w.version_no,0),sr.sealed_version_id IS NOT NULL
 FROM submission_records sr LEFT JOIN work_versions w ON w.id=sr.current_version_id
 WHERE sr.assignment_id=$1 AND sr.author_member_id=$2 FOR UPDATE OF sr`, r.assignment, r.member).Scan(&out.SubmissionID, &current, &sealed)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if sid != 0 && out.SubmissionID != sid {
		return forbidden
	}
	if sealed {
		return problem(409, "ASSIGNMENT_SEALED", "作业已封存")
	}
	var now time.Time
	if err = tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
		return err
	}
	if err = r.checkDeadline(now); err != nil {
		return err
	}
	if sid == 0 && current > 0 {
		return &Problem{409, "ALREADY_SUBMITTED", "已有提交，请使用换稿", map[string]any{"submissionId": out.SubmissionID, "currentVersionNo": current}}
	}
	if sid != 0 && !r.replace {
		return problem(409, "REPLACEMENT_NOT_ALLOWED", "该作业不允许换稿")
	}
	if base != current {
		return &Problem{409, "VERSION_CONFLICT", "作品已更新，请核对最新回执", map[string]any{"currentVersionNo": current}}
	}
	if out.SubmissionID == 0 {
		err = tx.QueryRow(ctx, `INSERT INTO submission_records(course_id,assignment_id,author_member_id)
 VALUES($1,$2,$3) RETURNING id`, r.course, r.assignment, r.member).Scan(&out.SubmissionID)
		if err != nil {
			return err
		}
	}
	out.VersionNo = current + 1
	err = tx.QueryRow(ctx, `INSERT INTO work_versions(assignment_id,submission_record_id,requirement_version_id,
 version_no,submitted_at,file_name,file_format,file_size,storage_key,request_key)
 VALUES($1,$2,$3,$4,clock_timestamp(),$5,$6,$7,$8,$9) RETURNING id`,
		r.assignment, out.SubmissionID, r.requirement, out.VersionNo, out.FileName, ext, out.FileSize, object, key).Scan(&out.WorkVersionID)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE submission_records SET current_version_id=$1 WHERE id=$2", out.WorkVersionID, out.SubmissionID); err != nil {
		return err
	}
	if err = tx.QueryRow(ctx, "INSERT INTO submission_receipts(work_version_id) VALUES($1) RETURNING id", out.WorkVersionID).Scan(&out.ReceiptID); err != nil {
		return err
	}
	// Timestamp after the file, references and receipt have all succeeded.
	if err = tx.QueryRow(ctx, "UPDATE work_versions SET submitted_at=clock_timestamp() WHERE id=$1 RETURNING submitted_at", out.WorkVersionID).Scan(&out.SubmittedAt); err != nil {
		return err
	}
	if err = r.checkDeadline(out.SubmittedAt); err != nil {
		return err
	}
	out.SubmittedAt = out.SubmittedAt.UTC()
	return nil
}

func (s *Service) Current(ctx context.Context, account, aid int64) (Receipt, error) {
	var out Receipt
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		r, err := authorize(ctx, tx, account, aid, 0, true)
		if err != nil {
			return err
		}
		// A read at the deadline can precede the next scheduled scan.
		if _, err = sealLocked(ctx, tx, aid); err != nil {
			return err
		}
		var sealed bool
		err = tx.QueryRow(ctx, `SELECT sr.id,sr.assignment_id,w.id,w.version_no,w.file_name,w.file_size,w.submitted_at,c.id,sr.sealed_version_id IS NOT NULL
 FROM submission_records sr JOIN work_versions w ON w.id=sr.current_version_id
 JOIN submission_receipts c ON c.work_version_id=w.id WHERE sr.assignment_id=$1 AND sr.author_member_id=$2`, aid, r.member).Scan(
			&out.SubmissionID, &out.AssignmentID, &out.WorkVersionID, &out.VersionNo, &out.FileName, &out.FileSize, &out.SubmittedAt, &out.ReceiptID, &sealed)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(404, "NO_VALID_SUBMISSION", "暂无有效提交")
		}
		if err != nil {
			return err
		}
		out.Status = "submitted"
		if sealed {
			out.Status = "sealed"
			out.SealedVersionNo = &out.VersionNo
		}
		out.SubmittedAt = out.SubmittedAt.UTC()
		return nil
	})
	return out, err
}

func (s *Service) History(ctx context.Context, account, sid int64) ([]Version, error) {
	var list []Version
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := authorize(ctx, tx, account, 0, sid, true); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT w.id,c.id,w.version_no,w.file_name,w.file_size,w.submitted_at,w.id=sr.current_version_id
 FROM submission_records sr JOIN work_versions w ON w.submission_record_id=sr.id
 JOIN submission_receipts c ON c.work_version_id=w.id WHERE sr.id=$1 ORDER BY w.version_no DESC`, sid)
		if err != nil {
			return err
		}
		list, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Version])
		return err
	})
	return list, err
}
