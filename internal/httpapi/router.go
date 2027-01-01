package httpapi

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/assignment"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/submission"
)

// handler 持有账号与会话服务；未通过 Option 注入的能力不注册路由。
type handler struct {
	sessions    SessionService
	files       http.Handler
	accounts    AccountService
	grants      GrantService
	assignments *assignment.Service
	submissions *submission.Service
}

func NewHandler(ready func(context.Context) error, sessions SessionService, options ...Option) http.Handler {
	h := &handler{sessions: sessions}
	for _, option := range options {
		if option != nil {
			option(h)
		}
	}
	router := http.NewServeMux()
	router.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, "{\"status\":\"ok\"}\n")
	})
	router.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if ready(ctx) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			io.WriteString(w, "{\"status\":\"unavailable\"}\n")
			return
		}
		io.WriteString(w, "{\"status\":\"ok\"}\n")
	})
	if sessions != nil {
		router.HandleFunc("POST /api/session", h.login)
		router.HandleFunc("GET /api/session", h.currentSession)
		router.HandleFunc("DELETE /api/session", h.logout)
		router.HandleFunc("PUT /api/me/password", h.changePassword)
		if h.assignments != nil {
			h.assignmentRoutes(router)
		}
		if h.submissions != nil {
			h.submissionRoutes(router)
		}
		if h.grants != nil {
			router.HandleFunc("GET /api/courses/{courseId}/qa-grants", h.ordinaryOnly(h.grantSettings))
			router.HandleFunc("PUT /api/courses/{courseId}/qa-grants", h.ordinaryOnly(h.setAnswerGrant))
		}
		if h.files != nil {
			router.HandleFunc("GET /api/work-versions/{versionId}/file", h.ordinaryOnly(h.workFile))
		}
	}
	if h.accounts != nil {
		router.HandleFunc("GET /api/me", h.ordinaryOnly(h.profile))
		// 待绑会话必须能申请与确认激活码，阶段限制由服务层按 purpose 复核。
		router.HandleFunc("POST /api/me/email-verifications", h.requestEmailVerification)
		router.HandleFunc("POST /api/me/email-verifications/{verificationId}/confirm", h.confirmEmailVerification)
		router.HandleFunc("POST /api/password-recovery", h.requestPasswordRecovery)
		router.HandleFunc("POST /api/password-recovery/confirm", h.confirmPasswordRecovery)
	}
	return router
}
