package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/access"
)

type GrantService interface {
	Settings(context.Context, int64, int64) (access.GrantSettings, error)
	SetAnswerGrant(context.Context, int64, int64, int64, int64, bool) error
}

func WithGrants(grants GrantService) Option {
	return func(h *handler) { h.grants = grants }
}

func (h *handler) grantSettings(w http.ResponseWriter, r *http.Request) {
	courseID, err := strconv.ParseInt(r.PathValue("courseId"), 10, 64)
	if err != nil || courseID <= 0 {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "课程编号无效")
		return
	}
	view, _ := SessionFrom(r.Context())
	settings, err := h.grants.Settings(r.Context(), view.AccountID, courseID)
	if err != nil {
		writeGrantError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (h *handler) setAnswerGrant(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeError(w, http.StatusForbidden, "ORIGIN_REJECTED", "请求来源不被允许")
		return
	}
	courseID, err := strconv.ParseInt(r.PathValue("courseId"), 10, 64)
	if err != nil || courseID <= 0 {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "课程编号无效")
		return
	}
	var body struct {
		AssignmentID int64 `json:"assignmentId"`
		MemberID     int64 `json:"memberId"`
		Granted      *bool `json:"granted"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.AssignmentID <= 0 || body.MemberID <= 0 || body.Granted == nil {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "请选择作业、助教和授权状态")
		return
	}
	view, _ := SessionFrom(r.Context())
	err = h.grants.SetAnswerGrant(r.Context(), view.AccountID, courseID, body.AssignmentID, body.MemberID, *body.Granted)
	if err != nil {
		writeGrantError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func writeGrantError(w http.ResponseWriter, err error) {
	if errors.Is(err, access.ErrGrantForbidden) {
		writeError(w, http.StatusForbidden, "GRANT_FORBIDDEN", "无权管理所选课程的答疑授权，或作业、助教不可用")
		return
	}
	writeInternal(w)
}
