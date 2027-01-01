package assignment

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type DB interface {
	Begin(context.Context) (pgx.Tx, error)
}

type Service struct{ db DB }

func New(db DB) *Service { return &Service{db: db} }

type Summary struct {
	ID          int64      `json:"id"`
	Title       string     `json:"title"`
	Deadline    string     `json:"deadline"`
	VersionNo   int        `json:"currentVersionNo"`
	VersionID   *int64     `json:"currentRequirementVersionId"`
	UpdatedAt   *time.Time `json:"updatedAt"`
	HasRevision bool       `json:"hasRevision"`
}

type QA struct {
	Open     bool       `json:"open"`
	ClosesAt *time.Time `json:"closesAt"`
}

type Assignment struct {
	Requirements
	ID               int64      `json:"id"`
	CourseID         int64      `json:"courseId"`
	Status           string     `json:"status"`
	AllowReplacement bool       `json:"allowReplacement"`
	DraftVersion     int64      `json:"draftVersion,omitempty"`
	VersionNo        int        `json:"currentVersionNo"`
	VersionID        *int64     `json:"currentRequirementVersionId"`
	UpdatedAt        time.Time  `json:"updatedAt"`
	PublishedAt      *time.Time `json:"publishedAt"`
	Publisher        *int64     `json:"publishedByMemberId"`
	RevisionSummary  *string    `json:"revisionSummary"`
	QA               *QA        `json:"qa"`
}

type Version struct {
	Requirements
	ID          int64     `json:"requirementVersionId"`
	Number      int       `json:"versionNo"`
	PublishedAt time.Time `json:"publishedAt"`
	Publisher   int64     `json:"publishedByMemberId"`
	Summary     *string   `json:"summary"`
}

type member struct {
	id               int64
	teacher, manager bool
}

func membership(ctx context.Context, tx pgx.Tx, account, course int64) (member, error) {
	var m member
	err := tx.QueryRow(ctx, `SELECT m.id, m.role='teacher', m.role='teacher' AND m.can_manage_assignments
 FROM course_members m JOIN accounts a ON a.id=m.account_id
 WHERE m.account_id=$1 AND m.course_id=$2 AND m.active AND a.active FOR SHARE OF m,a`, account, course).Scan(&m.id, &m.teacher, &m.manager)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, ErrForbidden
	}
	return m, err
}

func (s *Service) List(ctx context.Context, account, course int64) ([]Summary, error) {
	var list []Summary
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		m, err := membership(ctx, tx, account, course)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT a.id, COALESCE(v.title,a.draft_content->>'title',''),
   COALESCE(to_char(v.deadline AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),a.draft_content->>'deadline',''),
   COALESCE(v.version_no,0),v.id,COALESCE(v.published_at,(a.draft_content->>'updatedAt')::timestamptz),
   COALESCE(v.version_no>1,false)
   FROM assignments a LEFT JOIN assignment_requirement_versions v ON v.id=a.current_requirement_version_id
   WHERE a.course_id=$1 AND ($2 OR v.id IS NOT NULL) ORDER BY a.id DESC`, course, m.manager)
		if err != nil {
			return err
		}
		list, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Summary])
		return err
	})
	return list, err
}

// 详情与历史从同一份不可变快照读取，避免混用不同版本的格式和维度。
const versionQuery = `SELECT v.id,v.version_no,v.published_at,v.published_by_member_id,v.summary,
 v.title,v.description,v.deadline,v.timezone,v.max_size_bytes,
 ARRAY(SELECT extension FROM requirement_formats WHERE requirement_version_id=v.id ORDER BY extension),
 (SELECT jsonb_agg(jsonb_build_object('id',id,'name',name,'description',description) ORDER BY sort_no)
  FROM evaluation_criteria WHERE requirement_version_id=v.id)
 FROM assignment_requirement_versions v `

func scanVersion(row pgx.Row) (Version, error) {
	var v Version
	var deadline time.Time
	err := row.Scan(&v.ID, &v.Number, &v.PublishedAt, &v.Publisher, &v.Summary, &v.Title, &v.Description, &deadline, &v.Timezone,
		&v.Format.MaxBytes, &v.Format.Extensions, &v.Criteria)
	v.Deadline = deadline.UTC().Format(time.RFC3339Nano)
	return v, err
}

type draft struct {
	Requirements
	Version   int64     `json:"draftVersion"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func load(ctx context.Context, tx pgx.Tx, id int64) (Assignment, error) {
	var a Assignment
	var d *draft
	// 首发人和首发时间始终取 V1，更新时间和正文取当前要求版本。
	err := tx.QueryRow(ctx, `SELECT a.id,a.course_id,a.allow_replacement,a.draft_content,a.current_requirement_version_id,
 first_version.published_at,first_version.published_by_member_id,
 CASE WHEN q.assignment_id IS NOT NULL THEN jsonb_build_object('open',q.open,'closesAt',q.closes_at) END
 FROM assignments a
 LEFT JOIN assignment_requirement_versions first_version ON first_version.assignment_id=a.id AND first_version.version_no=1
 LEFT JOIN assignment_qa_spaces q ON q.assignment_id=a.id WHERE a.id=$1`, id).
		Scan(&a.ID, &a.CourseID, &a.AllowReplacement, &d, &a.VersionID, &a.PublishedAt, &a.Publisher, &a.QA)
	if err != nil {
		return a, err
	}
	if d != nil {
		a.Status = "draft"
		a.DraftVersion = max(1, d.Version) // 兼容尚未记录版本号的旧草稿。
		a.Requirements = d.Requirements
		a.UpdatedAt = d.UpdatedAt
		return a, nil
	}
	v, err := scanVersion(tx.QueryRow(ctx, versionQuery+"WHERE v.id=$1", *a.VersionID))
	if err != nil {
		return a, err
	}
	a.Status = "published"
	a.Requirements = v.Requirements
	a.VersionNo = v.Number
	a.UpdatedAt = v.PublishedAt
	a.RevisionSummary = v.Summary
	return a, nil
}

// 先锁作业，再用新的语句快照查成员及当前版本，等待并发写入后不会读到旧指针。
func access(ctx context.Context, tx pgx.Tx, account, id int64, write bool) (member, error) {
	query := "SELECT course_id FROM assignments WHERE id=$1"
	if write {
		query += " FOR UPDATE"
	} else {
		query += " FOR SHARE"
	}
	var course int64
	err := tx.QueryRow(ctx, query, id).Scan(&course)
	if errors.Is(err, pgx.ErrNoRows) {
		return member{}, ErrNotFound
	}
	if err != nil {
		return member{}, err
	}
	m, err := membership(ctx, tx, account, course)
	if !write && errors.Is(err, ErrForbidden) {
		return m, ErrNotFound
	}
	if err == nil && write && !m.manager {
		return m, ErrForbidden
	}
	return m, err
}

func (s *Service) Get(ctx context.Context, account, id int64) (Assignment, error) {
	var a Assignment
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		m, err := access(ctx, tx, account, id, false)
		if err != nil {
			return err
		}
		a, err = load(ctx, tx, id)
		if err == nil && a.Status == "draft" && !m.manager {
			return ErrNotFound
		}
		return err
	})
	if err != nil {
		return Assignment{}, err
	}
	return a, nil
}

func (s *Service) History(ctx context.Context, account, id int64) ([]Version, error) {
	var result []Version
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		m, err := access(ctx, tx, account, id, false)
		if err != nil {
			return err
		}
		// course-submission.yaml 的 listAssignmentRevisions 仅允许本班教师。
		if !m.teacher {
			return ErrForbidden
		}
		rows, err := tx.Query(ctx, versionQuery+"WHERE v.assignment_id=$1 ORDER BY v.version_no DESC", id)
		if err != nil {
			return err
		}
		result, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Version, error) { return scanVersion(row) })
		if err == nil && len(result) == 0 {
			return ErrNotFound
		}
		return err
	})
	return result, err
}
