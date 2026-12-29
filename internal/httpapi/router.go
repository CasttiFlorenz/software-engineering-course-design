package httpapi

import (
	"context"
	"io"
	"net/http"
	"time"
)

// handler 持有账号会话服务；为 nil 时只提供健康检查，便于仅验证基础设施。
type handler struct {
	sessions SessionService
	files    http.Handler
}

func NewHandler(ready func(context.Context) error, sessions SessionService, options ...Option) http.Handler {
	h := &handler{sessions: sessions}
	for _, option := range options {
		option(h)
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
		if h.files != nil {
			router.HandleFunc("GET /api/work-versions/{versionId}/file", h.ordinaryOnly(h.workFile))
		}
	}
	return router
}
