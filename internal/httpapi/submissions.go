package httpapi

import (
	"errors"
	"math"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/submission"
)

func WithSubmissions(s *submission.Service) Option {
	return func(h *handler) { h.submissions = s }
}

func (h *handler) submissionRoutes(mux *http.ServeMux) {
	const first = "/api/assignments/{assignmentId}/submissions"
	const versions = "/api/submissions/{submissionId}/versions"
	mux.HandleFunc("POST "+first, h.ordinaryOnly(h.uploadWork))
	mux.HandleFunc("POST "+versions, h.ordinaryOnly(h.uploadWork))
	mux.HandleFunc("GET "+first+"/me", h.ordinaryOnly(h.readSubmission))
	mux.HandleFunc("GET "+versions, h.ordinaryOnly(h.readSubmission))
}

func submissionTarget(w http.ResponseWriter, r *http.Request) (int64, bool) {
	raw := r.PathValue("submissionId")
	replacing := raw != ""
	if !replacing {
		raw = r.PathValue("assignmentId")
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, 400, "VALIDATION_FAILED", "作业或提交编号无效")
		return 0, false
	}
	return id, replacing
}

func (h *handler) readSubmission(w http.ResponseWriter, r *http.Request) {
	id, versions := submissionTarget(w, r)
	if id == 0 {
		return
	}
	view, _ := SessionFrom(r.Context())
	if versions {
		data, err := h.submissions.History(r.Context(), view.AccountID, id)
		submissionResponse(w, 200, data, err)
		return
	}
	data, err := h.submissions.Current(r.Context(), view.AccountID, id)
	submissionResponse(w, 200, data, err)
}

// 必须只接收一个文件。换稿还需表单内唯一的基准版本，不能从 URL 参数补齐。
func workParts(form *multipart.Form, replacing bool) (*multipart.FileHeader, int) {
	parts := form.File["file"]
	if len(form.File) != 1 || len(parts) != 1 || parts[0].Size == 0 || !utf8.ValidString(parts[0].Filename) || strings.TrimSpace(parts[0].Filename) == "" || strings.ContainsRune(parts[0].Filename, 0) {
		return nil, 0
	}
	if !replacing && len(form.Value) == 0 {
		return parts[0], 0
	}
	versions := form.Value["baseVersion"]
	if !replacing || len(form.Value) != 1 || len(versions) != 1 {
		return nil, 0
	}
	base, err := strconv.ParseUint(versions[0], 10, 31)
	if err != nil || base == 0 {
		return nil, 0
	}
	return parts[0], int(base)
}

func (h *handler) uploadWork(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeError(w, 403, "ORIGIN_REJECTED", "请求来源不被允许")
		return
	}
	id, replacing := submissionTarget(w, r)
	if id == 0 {
		return
	}
	keys := r.Header.Values("Idempotency-Key")
	if len(keys) != 1 || strings.TrimSpace(keys[0]) == "" || !utf8.ValidString(keys[0]) || utf8.RuneCountInString(keys[0]) > 64 || strings.ContainsRune(keys[0], 0) {
		writeError(w, 400, "VALIDATION_FAILED", "请提供唯一且不超过 64 个字符的请求键")
		return
	}
	view, _ := SessionFrom(r.Context())
	var assignmentID, submissionID int64
	if replacing {
		submissionID = id
	} else {
		assignmentID = id
	}
	limit, err := h.submissions.UploadLimit(r.Context(), view.AccountID, assignmentID, submissionID)
	if err != nil {
		submissionResponse(w, 0, nil, err)
		return
	}
	// 预留表单头和分隔符的开销。超过 256 KiB 的文件流落在临时文件，退出时清理。
	const overhead = 64 << 10
	r.Body = http.MaxBytesReader(w, r.Body, min(limit, math.MaxInt64-overhead)+overhead)
	if err := r.ParseMultipartForm(256 << 10); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) || errors.Is(err, multipart.ErrMessageTooLarge) {
			writeError(w, 413, "FILE_TOO_LARGE", "上传内容超过允许的大小")
		} else {
			writeError(w, 400, "VALIDATION_FAILED", "请使用完整的表单上传作品")
		}
		return
	}
	defer r.MultipartForm.RemoveAll()
	part, base := workParts(r.MultipartForm, replacing)
	if part == nil {
		writeError(w, 400, "VALIDATION_FAILED", "请提交一个非空作品文件，换稿时须提供基准版本号")
		return
	}
	file, err := part.Open()
	if err != nil {
		writeInternal(w)
		return
	}
	defer file.Close()
	var receipt submission.Receipt
	if replacing {
		receipt, err = h.submissions.Replace(r.Context(), view.AccountID, id, base, keys[0], part.Filename, file)
	} else {
		receipt, err = h.submissions.Submit(r.Context(), view.AccountID, id, keys[0], part.Filename, file)
	}
	submissionResponse(w, 201, receipt, err)
}

func submissionResponse(w http.ResponseWriter, success int, data any, err error) {
	if err == nil {
		writeJSON(w, success, data)
		return
	}
	var p *submission.Problem
	if errors.As(err, &p) {
		writeJSON(w, p.Status, struct {
			Code    string         `json:"code"`
			Message string         `json:"message"`
			Details map[string]any `json:"details,omitempty"`
		}{p.Code, p.Message, p.Details})
		return
	}
	writeInternal(w)
}
