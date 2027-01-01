package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/assignment"
)

func WithAssignments(s *assignment.Service) Option {
	return func(h *handler) { h.assignments = s }
}

type assignmentAction func(http.ResponseWriter, *http.Request, int64, int64)

func (h *handler) assignmentRoutes(mux *http.ServeMux) {
	route := func(pattern, key string, action assignmentAction) {
		mux.HandleFunc(pattern, h.ordinaryOnly(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead && !sameOrigin(r) {
				writeError(w, 403, "ORIGIN_REJECTED", "请求来源不被允许")
				return
			}
			id, err := strconv.ParseInt(r.PathValue(key), 10, 64)
			if err != nil || id <= 0 {
				writeError(w, 400, "VALIDATION_FAILED", "课程或作业编号无效")
				return
			}
			view, _ := SessionFrom(r.Context())
			action(w, r, view.AccountID, id)
		}))
	}
	const course = "/api/courses/{courseId}/assignments"
	const item = "/api/assignments/{assignmentId}"
	route("GET "+course, "courseId", func(w http.ResponseWriter, r *http.Request, user, id int64) {
		list, err := h.assignments.List(r.Context(), user, id)
		assignmentResponse(w, 200, list, err)
	})
	route("POST "+course, "courseId", h.writeDraft)
	route("PUT "+item, "assignmentId", h.writeDraft)
	route("GET "+item, "assignmentId", func(w http.ResponseWriter, r *http.Request, user, id int64) {
		a, err := h.assignments.Get(r.Context(), user, id)
		assignmentResponse(w, 200, a, err)
	})
	route("POST "+item+"/publish", "assignmentId", func(w http.ResponseWriter, r *http.Request, user, id int64) {
		a, err := h.assignments.Publish(r.Context(), user, id, draftVersion(r))
		assignmentResponse(w, 200, a, err)
	})
	route("GET "+item+"/revisions", "assignmentId", func(w http.ResponseWriter, r *http.Request, user, id int64) {
		versions, err := h.assignments.History(r.Context(), user, id)
		assignmentResponse(w, 200, versions, err)
	})
	route("POST "+item+"/revisions", "assignmentId", func(w http.ResponseWriter, r *http.Request, user, id int64) {
		var change assignment.Revision
		if !decodeJSON(w, r, &change) {
			return
		}
		a, err := h.assignments.Revise(r.Context(), user, id, change)
		assignmentResponse(w, 200, a, err)
	})
}

// 无效版本统一交给服务在鉴权后拒绝，避免泄露受限作业状态。
func draftVersion(r *http.Request) int64 {
	values := r.Header.Values("X-Draft-Version")
	if len(values) != 1 {
		return 0
	}
	v, err := strconv.ParseInt(values[0], 10, 64)
	if err != nil {
		return 0
	}
	return v
}

// 草稿允许空内容，但 PUT 必须携带完整的字段结构，避免部分更新覆盖其余字段。
func (h *handler) writeDraft(w http.ResponseWriter, r *http.Request, user, id int64) {
	var input struct {
		Title       *string `json:"title"`
		Description *string `json:"description"`
		Deadline    *string `json:"deadline"`
		Timezone    *string `json:"timezone"`
		Format      struct {
			Extensions []string `json:"allowedExtensions"`
			MaxBytes   *int64   `json:"maxSizeBytes"`
		} `json:"format"`
		Criteria []assignment.Criterion `json:"criteria"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if input.Title == nil || input.Description == nil || input.Deadline == nil || input.Timezone == nil ||
		input.Format.Extensions == nil || input.Format.MaxBytes == nil || input.Criteria == nil {
		writeError(w, 400, "VALIDATION_FAILED", "请提交完整的草稿结构")
		return
	}
	draft := assignment.Requirements{
		Title: *input.Title, Description: *input.Description, Deadline: *input.Deadline, Timezone: *input.Timezone,
		Format: assignment.Format{Extensions: input.Format.Extensions, MaxBytes: *input.Format.MaxBytes}, Criteria: input.Criteria,
	}
	if r.Method == http.MethodPost {
		a, err := h.assignments.Create(r.Context(), user, id, draft)
		assignmentResponse(w, 201, a, err)
		return
	}
	a, err := h.assignments.Save(r.Context(), user, id, draftVersion(r), draft)
	assignmentResponse(w, 200, a, err)
}

func assignmentResponse(w http.ResponseWriter, success int, data any, err error) {
	if err == nil {
		writeJSON(w, success, data)
		return
	}
	var p *assignment.Problem
	if !errors.As(err, &p) {
		writeInternal(w)
		return
	}
	status := http.StatusBadRequest
	switch p.Code {
	case "ASSIGNMENT_NOT_FOUND":
		status = http.StatusNotFound
	case "FORBIDDEN":
		status = http.StatusForbidden
	case "VERSION_CONFLICT", "DRAFT_CONFLICT", "ASSIGNMENT_ALREADY_PUBLISHED", "DEADLINE_PASSED", "CRITERION_LOCKED":
		status = http.StatusConflict
	}
	writeJSON(w, status, p)
}
