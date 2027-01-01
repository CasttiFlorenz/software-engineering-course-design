package assignment

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// 创建与整体替换共用草稿结构。草稿内不保留客户端给出的维度主键。
func (s *Service) Create(ctx context.Context, account, course int64, r Requirements) (Assignment, error) {
	var a Assignment
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		m, err := membership(ctx, tx, account, course)
		if err != nil {
			return err
		}
		if !m.manager {
			return ErrForbidden
		}
		if !r.Format.validExtensions() {
			return invalid("format.allowedExtensions")
		}
		var id int64
		err = tx.QueryRow(ctx, `INSERT INTO assignments(course_id,allow_replacement,draft_content)
   VALUES ($1,true,$2) RETURNING id`, course, newDraft(r, 1)).Scan(&id)
		if err != nil {
			return err
		}
		a, err = load(ctx, tx, id)
		return err
	})
	return a, err
}

func newDraft(r Requirements, version int64) draft {
	for i := range r.Criteria {
		r.Criteria[i].ID = 0
	}
	return draft{Requirements: r, Version: version, UpdatedAt: time.Now().UTC()}
}

// 保存与首发都要在锁定作业后检查教师实际看到的草稿。
func (a Assignment) checkDraft(expected int64) error {
	if a.VersionID != nil {
		return ErrPublished
	}
	if expected <= 0 {
		return &Problem{Code: "VALIDATION_FAILED", Message: "请重新打开草稿以获取有效的草稿版本号"}
	}
	if a.DraftVersion != expected {
		return &Problem{Code: "DRAFT_CONFLICT", Message: "草稿已在其他窗口更新，请核对最新内容"}
	}
	return nil
}

func (s *Service) Save(ctx context.Context, account, id, expected int64, r Requirements) (Assignment, error) {
	var a Assignment
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := access(ctx, tx, account, id, true); err != nil {
			return err
		}
		current, err := load(ctx, tx, id)
		if err != nil {
			return err
		}
		if err = current.checkDraft(expected); err != nil {
			return err
		}
		if !r.Format.validExtensions() {
			return invalid("format.allowedExtensions")
		}
		if _, err = tx.Exec(ctx, `UPDATE assignments SET draft_content=$2 WHERE id=$1`, id, newDraft(r, expected+1)); err != nil {
			return err
		}
		a, err = load(ctx, tx, id)
		return err
	})
	return a, err
}

// Publish 只发布已保存的草稿，Revise 只能追加新快照。
func (s *Service) Publish(ctx context.Context, account, id, expected int64) (Assignment, error) {
	return s.appendVersion(ctx, account, id, expected, nil)
}

func (s *Service) Revise(ctx context.Context, account, id int64, change Revision) (Assignment, error) {
	return s.appendVersion(ctx, account, id, 0, &change)
}

func (s *Service) appendVersion(ctx context.Context, account, id, expectedDraft int64, change *Revision) (Assignment, error) {
	var result Assignment
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		m, err := access(ctx, tx, account, id, true)
		if err != nil {
			return err
		}
		current, err := load(ctx, tx, id)
		if err != nil {
			return err
		}
		var now time.Time
		if err = tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
			return err
		}
		next := current.Requirements
		var summary *string
		if change == nil {
			if err = current.checkDraft(expectedDraft); err != nil {
				return err
			}
			if err = next.validate(now); err != nil {
				return err
			}
		} else {
			if change.Criteria != nil && change.BaseVersion == current.VersionNo && current.VersionID != nil {
				if err = checkFrozenCriteria(ctx, tx, current, *change.Criteria); err != nil {
					return err
				}
			}
			next, err = change.apply(current, now)
			if err != nil {
				return err
			}
			summary = &change.Summary
		}
		if err = insertVersion(ctx, tx, current, next, m.id, now, summary); err != nil {
			return err
		}
		if change == nil {
			if err = openQA(ctx, tx, current); err != nil {
				return err
			}
		}
		result, err = load(ctx, tx, id)
		return err
	})
	return result, err
}

// M1 未创建互评轮次表。后续轮次按概要设计引用要求版本，不能用交稿记录推断维度已冻结。
func checkFrozenCriteria(ctx context.Context, tx pgx.Tx, a Assignment, next []Criterion) error {
	if slices.EqualFunc(a.Criteria, next, func(x, y Criterion) bool {
		return x.Name == y.Name && x.Description == y.Description
	}) {
		return nil
	}
	var available bool
	if err := tx.QueryRow(ctx, "SELECT to_regclass('review_rounds') IS NOT NULL").Scan(&available); err != nil || !available {
		return err
	}
	var frozen bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM review_rounds WHERE assignment_id=$1 AND requirement_version_id IS NOT NULL
	)`, a.ID).Scan(&frozen)
	if err != nil {
		return err
	}
	if frozen {
		return &Problem{Code: "CRITERION_LOCKED", Message: "互评已引用的评价维度不可修改"}
	}
	return nil
}

func insertVersion(ctx context.Context, tx pgx.Tx, a Assignment, r Requirements, publisher int64, now time.Time, summary *string) error {
	deadline, err := time.Parse(time.RFC3339Nano, r.Deadline)
	if err != nil {
		return err
	}
	var version int64
	err = tx.QueryRow(ctx, `INSERT INTO assignment_requirement_versions
 (course_id,assignment_id,version_no,title,description,deadline,timezone,max_size_bytes,summary,published_by_member_id,published_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`,
		a.CourseID, a.ID, a.VersionNo+1, r.Title, r.Description, deadline, r.Timezone, r.Format.MaxBytes, summary, publisher, now).Scan(&version)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO requirement_formats(requirement_version_id,extension)
 SELECT $1,unnest($2::text[])`, version, r.Format.Extensions); err != nil {
		return err
	}
	// 每个版本都有自己的维度主键，旧回执和封存稿始终引用原版本。
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"evaluation_criteria"}, []string{"requirement_version_id", "sort_no", "name", "description"},
		pgx.CopyFromSlice(len(r.Criteria), func(i int) ([]any, error) {
			c := r.Criteria[i]
			return []any{version, i + 1, strings.TrimSpace(c.Name), c.Description}, nil
		}))
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE assignments SET draft_content=NULL,current_requirement_version_id=$2 WHERE id=$1`, a.ID, version)
	return err
}

func openQA(ctx context.Context, tx pgx.Tx, a Assignment) error {
	if _, err := tx.Exec(ctx, `INSERT INTO assignment_qa_spaces(assignment_id) VALUES ($1)`, a.ID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO assignment_qa_staff(course_id,assignment_id,member_id)
 SELECT m.course_id,$1,m.id FROM course_members m JOIN accounts u ON u.id=m.account_id
 WHERE m.course_id=$2 AND m.role='teacher' AND m.active AND u.active`, a.ID, a.CourseID)
	return err
}
