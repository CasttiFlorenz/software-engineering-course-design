// Package assignment implements UC-01 through UC-03.
package assignment

import (
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // The runtime image need not contain a zoneinfo database.

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/storage"
)

type Format struct {
	Extensions []string `json:"allowedExtensions"`
	MaxBytes   int64    `json:"maxSizeBytes"`
}

// 草稿可以暂不选格式，但已选的格式必须能交稿，且不能重复。
func (f Format) validExtensions() bool {
	seen := make(map[string]bool)
	for _, ext := range f.Extensions {
		if !storage.SupportsExtension(ext) || seen[ext] {
			return false
		}
		seen[ext] = true
	}
	return true
}

type Criterion struct {
	ID          int64  `json:"id,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type Requirements struct {
	Title       string      `json:"title"`
	Description string      `json:"description"`
	Format      Format      `json:"format"`
	Deadline    string      `json:"deadline"`
	Timezone    string      `json:"timezone"`
	Criteria    []Criterion `json:"criteria"`
}

type Revision struct {
	BaseVersion int          `json:"baseVersion"`
	Summary     string       `json:"summary"`
	Title       *string      `json:"title"`
	Description *string      `json:"description"`
	Format      *Format      `json:"format"`
	Deadline    *string      `json:"deadline"`
	Timezone    *string      `json:"timezone"`
	Criteria    *[]Criterion `json:"criteria"`
}

type Problem struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

func (p *Problem) Error() string { return p.Code }

var (
	ErrForbidden = &Problem{Code: "FORBIDDEN", Message: "没有该课程的作业管理权限"}
	ErrNotFound  = &Problem{Code: "ASSIGNMENT_NOT_FOUND", Message: "作业不存在或不可见"}
	ErrPublished = &Problem{Code: "ASSIGNMENT_ALREADY_PUBLISHED", Message: "已发布作业请使用更正功能"}
)

func invalid(fields ...string) *Problem {
	return &Problem{"VALIDATION_FAILED", "请检查作业要求中的标记字段", map[string]any{"fields": fields}}
}

// 草稿可以不完整。发布时一次返回全部错误，避免教师逐个字段反复提交。
func (r Requirements) validate(now time.Time) error {
	var fields []string
	required := func(field, value string) {
		if strings.TrimSpace(value) == "" {
			fields = append(fields, field)
		}
	}
	required("title", r.Title)
	required("description", r.Description)
	if _, err := time.LoadLocation(r.Timezone); err != nil || r.Timezone == "" || r.Timezone == "Local" {
		fields = append(fields, "timezone")
	}
	if r.Format.MaxBytes <= 0 {
		fields = append(fields, "format.maxSizeBytes")
	}
	if len(r.Format.Extensions) == 0 || !r.Format.validExtensions() {
		fields = append(fields, "format.allowedExtensions")
	}
	if len(r.Criteria) == 0 {
		fields = append(fields, "criteria")
	}
	for i, c := range r.Criteria {
		required(fmt.Sprintf("criteria[%d].name", i), c.Name)
		required(fmt.Sprintf("criteria[%d].description", i), c.Description)
	}
	deadline, err := time.Parse(time.RFC3339Nano, r.Deadline)
	if err != nil || !deadline.Truncate(time.Microsecond).After(now) {
		if len(fields) == 0 {
			return &Problem{"DEADLINE_INVALID", "截止时间必须晚于当前时间", map[string]any{"field": "deadline"}}
		}
		fields = append(fields, "deadline")
	}
	if len(fields) > 0 {
		return invalid(fields...)
	}
	return nil
}

// 调用方先锁定作业，随后读取当前版本。省略的字段继承当前快照。
func (change Revision) apply(current Assignment, now time.Time) (Requirements, error) {
	if current.VersionNo == 0 || change.BaseVersion <= 0 {
		return Requirements{}, invalid("baseVersion")
	}
	if change.BaseVersion != current.VersionNo {
		return Requirements{}, &Problem{"VERSION_CONFLICT", "要求已更新，请核对最新版本", map[string]any{"currentVersionNo": current.VersionNo}}
	}
	if strings.TrimSpace(change.Summary) == "" {
		return Requirements{}, invalid("summary")
	}
	deadline, err := time.Parse(time.RFC3339Nano, current.Deadline)
	if err != nil {
		return Requirements{}, err
	}
	if !deadline.After(now) {
		return Requirements{}, &Problem{Code: "DEADLINE_PASSED", Message: "作业已截止，不能重新开放"}
	}
	next := current.Requirements
	if change.Title != nil {
		next.Title = *change.Title
	}
	if change.Description != nil {
		next.Description = *change.Description
	}
	if change.Format != nil {
		next.Format = *change.Format
	}
	if change.Deadline != nil {
		next.Deadline = *change.Deadline
	}
	if change.Timezone != nil {
		next.Timezone = *change.Timezone
	}
	if change.Criteria != nil {
		next.Criteria = *change.Criteria
	}
	return next, next.validate(now)
}
