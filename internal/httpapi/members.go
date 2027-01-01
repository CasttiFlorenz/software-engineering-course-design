package httpapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/identity"
)

type MemberService interface {
	CourseMembers(context.Context, int64, int64) ([]identity.Member, error)
	EnrollStudent(context.Context, int64, int64, identity.StudentInput) (identity.Enrollment, error)
	ImportStudents(context.Context, int64, int64, []byte) ([]identity.ImportRow, error)
	RemoveStudent(context.Context, int64, int64, int64) error
	ResetTemporaryPassword(context.Context, int64, int64, int64) (string, error)
}

func WithMembers(members MemberService) Option {
	return func(h *handler) { h.members = members }
}

func (h *handler) registerMembers(router *http.ServeMux) {
	router.HandleFunc("GET /api/courses/{courseId}/members", h.memberRequest(false, false, h.listMembers))
	router.HandleFunc("POST /api/courses/{courseId}/members", h.memberRequest(true, false, h.addMember))
	router.HandleFunc("POST /api/courses/{courseId}/members/import", h.memberRequest(true, false, h.importMembers))
	router.HandleFunc("DELETE /api/courses/{courseId}/members/{memberId}", h.memberRequest(true, true, h.removeMember))
	router.HandleFunc("POST /api/courses/{courseId}/members/{memberId}/temporary-password", h.memberRequest(true, true, h.resetTemporaryPassword))
}

func (h *handler) memberRequest(write, target bool, next func(http.ResponseWriter, *http.Request, int64, int64, int64)) http.HandlerFunc {
	return h.ordinaryOnly(func(w http.ResponseWriter, r *http.Request) {
		if write && !sameOrigin(r) {
			writeError(w, http.StatusForbidden, "ORIGIN_REJECTED", "请求来源不被允许")
			return
		}
		courseID, err := strconv.ParseInt(r.PathValue("courseId"), 10, 64)
		if err != nil || courseID <= 0 {
			writeError(w, http.StatusBadRequest, "INVALID_INPUT", "课程编号无效")
			return
		}
		var memberID int64
		if target {
			memberID, err = strconv.ParseInt(r.PathValue("memberId"), 10, 64)
			if err != nil || memberID <= 0 {
				writeError(w, http.StatusBadRequest, "INVALID_INPUT", "成员编号无效")
				return
			}
		}
		view, _ := SessionFrom(r.Context())
		next(w, r, view.AccountID, courseID, memberID)
	})
}

func (h *handler) listMembers(w http.ResponseWriter, r *http.Request, actor, course, _ int64) {
	items, err := h.members.CourseMembers(r.Context(), actor, course)
	if writeMemberError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Items []identity.Member `json:"items"`
	}{items})
}

func (h *handler) addMember(w http.ResponseWriter, r *http.Request, actor, course, _ int64) {
	var input identity.StudentInput
	if !decodeJSON(w, r, &input) {
		return
	}
	result, err := h.members.EnrollStudent(r.Context(), actor, course, input)
	if !writeMemberError(w, err) {
		writeJSON(w, http.StatusOK, result)
	}
}

func (h *handler) importMembers(w http.ResponseWriter, r *http.Request, actor, course, _ int64) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	reader, err := r.MultipartReader()
	if err != nil {
		writeMemberError(w, identity.ErrMemberInput)
		return
	}
	part, err := reader.NextPart()
	if err != nil || part.FormName() != "file" || part.FileName() == "" {
		writeMemberError(w, identity.ErrMemberInput)
		return
	}
	data, err := io.ReadAll(part)
	if err != nil {
		writeMemberError(w, identity.ErrMemberInput)
		return
	}
	if _, err := reader.NextPart(); !errors.Is(err, io.EOF) {
		writeMemberError(w, identity.ErrMemberInput)
		return
	}
	rows, err := h.members.ImportStudents(r.Context(), actor, course, data)
	if !writeMemberError(w, err) {
		writeJSON(w, http.StatusOK, struct {
			Rows []identity.ImportRow `json:"rows"`
		}{rows})
	}
}

func (h *handler) removeMember(w http.ResponseWriter, r *http.Request, actor, course, member int64) {
	if !writeMemberError(w, h.members.RemoveStudent(r.Context(), actor, course, member)) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *handler) resetTemporaryPassword(w http.ResponseWriter, r *http.Request, actor, course, member int64) {
	password, err := h.members.ResetTemporaryPassword(r.Context(), actor, course, member)
	if !writeMemberError(w, err) {
		writeJSON(w, http.StatusOK, struct {
			TemporaryPassword string `json:"temporaryPassword"`
		}{password})
	}
}

func writeMemberError(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, identity.ErrMemberInput):
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "请核对学号和姓名，或上传最多 100 行的 UTF-8 CSV（表头 login,name）")
	case errors.Is(err, identity.ErrMemberForbidden):
		writeError(w, http.StatusForbidden, "MEMBER_FORBIDDEN", "只有本课有效教师可管理课程成员")
	case errors.Is(err, identity.ErrMemberNotFound):
		writeError(w, http.StatusNotFound, "MEMBER_NOT_FOUND", "找不到符合条件的本课学生")
	case errors.Is(err, identity.ErrMemberConflict):
		writeError(w, http.StatusConflict, "MEMBER_CONFLICT", "账号或成员状态有冲突，请刷新名单后核对")
	default:
		writeInternal(w)
	}
	return true
}
