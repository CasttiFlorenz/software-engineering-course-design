package httpapi

import (
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/identity"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/submission"
)

func TestSubmissionGuards(t *testing.T) {
	const first = "/api/assignments/11/submissions"
	const versions = "/api/submissions/42/versions"
	restricted := ordinaryView()
	restricted.Activation = identity.ActivationPendingEmail
	for _, tc := range []struct {
		method, path, key, origin string
		view                      identity.SessionView
		status                    int
	}{
		{"GET", first + "/me", "", "", restricted, 403},
		{"GET", versions, "", "", restricted, 403},
		{"POST", first, "test", "", restricted, 403},
		{"POST", versions, "test", "", restricted, 403},
		{"POST", first, "test", "https://outside.invalid", ordinaryView(), 403},
		{"POST", versions, "test", "https://outside.invalid", ordinaryView(), 403},
		{"POST", first, "", "", ordinaryView(), 400},
		{"POST", versions, strings.Repeat("a", 65), "", ordinaryView(), 400},
		{"GET", "/api/submissions/0/versions", "", "", ordinaryView(), 400},
		{"GET", "/api/assignments/no/submissions/me", "", "", ordinaryView(), 400},
	} {
		// 这些拒绝都要在访问数据库或文件前完成。
		h := NewHandler(nil, &fakeSessions{resolveView: tc.view}, WithSubmissions(&submission.Service{}))
		req := httptest.NewRequest(tc.method, tc.path, nil)
		if tc.key != "" {
			req.Header.Set("Idempotency-Key", tc.key)
		}
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != tc.status || rr.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s %s: got %d, want %d", tc.method, tc.path, rr.Code, tc.status)
		}
	}
}

func TestWorkParts(t *testing.T) {
	file := &multipart.FileHeader{Filename: "课程报告.txt", Size: 123}
	for _, tc := range []struct {
		replacing bool
		files     []*multipart.FileHeader
		values    []string
		want      bool
	}{
		{false, []*multipart.FileHeader{file}, nil, true},
		{false, []*multipart.FileHeader{file, file}, nil, false},
		{false, []*multipart.FileHeader{{Filename: "empty.txt"}}, nil, false},
		{false, []*multipart.FileHeader{file}, []string{"1"}, false},
		{true, []*multipart.FileHeader{file}, nil, false},
		{true, []*multipart.FileHeader{file}, []string{"0"}, false},
		{true, []*multipart.FileHeader{file}, []string{"1", "2"}, false},
		{true, []*multipart.FileHeader{file}, []string{"2147483648"}, false},
		{true, []*multipart.FileHeader{file}, []string{"2"}, true},
	} {
		form := &multipart.Form{File: map[string][]*multipart.FileHeader{"file": tc.files}}
		if tc.values != nil {
			form.Value = map[string][]string{"baseVersion": tc.values}
		}
		header, base := workParts(form, tc.replacing)
		if (header != nil) != tc.want || tc.want && tc.replacing && base != 2 {
			t.Errorf("replacement %v, files %d, versions %v: header=%v base=%d", tc.replacing, len(tc.files), tc.values, header, base)
		}
	}
}

func TestSubmissionProblemShape(t *testing.T) {
	rr := httptest.NewRecorder()
	submissionResponse(rr, 201, nil, &submission.Problem{Status: 409, Code: "VERSION_CONFLICT", Message: "请核对版本", Details: map[string]any{"currentVersionNo": 3}})
	var data map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &data); err != nil || rr.Code != 409 || data["code"] != "VERSION_CONFLICT" || data["details"] == nil || len(data) != 3 {
		t.Fatal(rr.Body.String())
	}
}
