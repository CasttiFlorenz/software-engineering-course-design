package assignment

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func valid(now time.Time) Requirements {
	return Requirements{Title: "报告", Description: "说明", Format: Format{[]string{"pdf"}, 1024},
		Deadline: now.Add(time.Hour).Format(time.RFC3339), Timezone: "Asia/Shanghai",
		Criteria: []Criterion{{Name: "完整性", Description: "覆盖各章节"}}}
}

func TestPublishRequirements(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := valid(now).validate(now); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		edit  func(*Requirements)
		field string
	}{
		{"blank title", func(r *Requirements) { r.Title = "　 " }, "title"},
		{"empty description", func(r *Requirements) { r.Description = "" }, "description"},
		{"zone", func(r *Requirements) { r.Timezone = "Invalid/Location" }, "timezone"},
		{"no criteria", func(r *Requirements) { r.Criteria = nil }, "criteria"},
		{"criterion name", func(r *Requirements) { r.Criteria[0].Name = " " }, "criteria[0].name"},
		{"criterion description", func(r *Requirements) { r.Criteria[0].Description = "" }, "criteria[0].description"},
		{"size", func(r *Requirements) { r.Format.MaxBytes = 0 }, "format.maxSizeBytes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := valid(now)
			tc.edit(&r)
			var p *Problem
			if !errors.As(r.validate(now), &p) || !reflect.DeepEqual(p.Details["fields"], []string{tc.field}) {
				t.Fatalf("want %s, got %+v", tc.field, p)
			}
		})
	}
	for _, deadline := range []string{"", "bad", "2027-01-01T08:00:00+08:00", "2026-12-31T23:59:59Z"} {
		r := valid(now)
		r.Deadline = deadline
		var p *Problem
		if !errors.As(r.validate(now), &p) || p.Code != "DEADLINE_INVALID" {
			t.Fatalf("accepted %q", deadline)
		}
	}
	var p *Problem
	if !errors.As((Requirements{}).validate(now), &p) || len(p.Details["fields"].([]string)) != 7 {
		t.Fatal("missing aggregate validation errors")
	}
}

func TestPublishAndReviseFormats(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	current := Assignment{VersionNo: 1, Requirements: valid(now)}
	for _, tc := range []struct {
		name       string
		extensions []string
		allowed    bool
	}{
		{"pdf", []string{"pdf"}, true},
		{"txt", []string{"txt"}, true},
		{"both", []string{"txt", "pdf"}, true},
		{"empty", nil, false},
		{"docx", []string{"docx"}, false},
		{"mixed", []string{"pdf", "docx"}, false},
		{"unknown", []string{"zip"}, false},
		{"dot", []string{".pdf"}, false},
		{"uppercase", []string{"PDF"}, false},
		{"duplicates", []string{"txt", "txt"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := valid(now)
			r.Format.Extensions = tc.extensions
			change := Revision{BaseVersion: 1, Summary: "更正格式", Format: &r.Format}
			next, revisionErr := change.apply(current, now)
			// 局部更正省略格式时，继承自旧版本的扩展名同样需要校验。
			title := "更正后标题"
			partial := Revision{BaseVersion: 1, Summary: "标题勘误", Title: &title}
			inherited, inheritedErr := partial.apply(Assignment{VersionNo: 1, Requirements: r}, now)
			for op, err := range map[string]error{
				"publish": r.validate(now), "revise": revisionErr, "inherit": inheritedErr,
			} {
				if tc.allowed {
					if err != nil {
						t.Errorf("%s: %v", op, err)
					}
					continue
				}
				var p *Problem
				if !errors.As(err, &p) || p.Code != "VALIDATION_FAILED" ||
					!reflect.DeepEqual(p.Details["fields"], []string{"format.allowedExtensions"}) {
					t.Errorf("%s: expected format error, got %+v", op, err)
				}
			}
			if tc.allowed && (!reflect.DeepEqual(next.Format, r.Format) || !reflect.DeepEqual(inherited.Format, r.Format)) {
				t.Errorf("expected %+v, got revised %+v, inherited %+v", r.Format, next.Format, inherited.Format)
			}
		})
	}
}

func TestDraftVersion(t *testing.T) {
	d := Assignment{DraftVersion: 3}
	if err := d.checkDraft(3); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		expected int64
		code     string
	}{{0, "VALIDATION_FAILED"}, {-1, "VALIDATION_FAILED"}, {2, "DRAFT_CONFLICT"}, {4, "DRAFT_CONFLICT"}} {
		var p *Problem
		if err := d.checkDraft(tc.expected); !errors.As(err, &p) || p.Code != tc.code {
			t.Errorf("draft version %d: got %v, want %s", tc.expected, err, tc.code)
		}
	}
	id := int64(42)
	if err := (Assignment{VersionID: &id}).checkDraft(0); !errors.Is(err, ErrPublished) {
		t.Fatalf("expected already published, got %v", err)
	}
}

func TestRevision(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	current := Assignment{VersionNo: 1, Requirements: valid(now)}
	title := "新版"
	change := Revision{BaseVersion: 1, Summary: "标题勘误", Title: &title}
	next, err := change.apply(current, now)
	if err != nil || next.Title != title || next.Description != current.Description || current.Title == title {
		t.Fatal("partial change damaged snapshot")
	}
	for _, tc := range []struct {
		change Revision
		at     time.Time
		code   string
	}{
		{Revision{BaseVersion: 1, Summary: " "}, now, "VALIDATION_FAILED"},
		{Revision{BaseVersion: 0}, now, "VALIDATION_FAILED"},
		{Revision{BaseVersion: 2, Summary: "冲突"}, now, "VERSION_CONFLICT"},
		{change, now.Add(time.Hour), "DEADLINE_PASSED"},
	} {
		_, err := tc.change.apply(current, tc.at)
		var p *Problem
		if !errors.As(err, &p) || p.Code != tc.code {
			t.Fatalf("want %s got %v", tc.code, err)
		}
	}
}
