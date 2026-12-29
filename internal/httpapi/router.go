package httpapi

import (
	"context"
	"io"
	"net/http"
	"time"
)

func NewHandler(ready func(context.Context) error) http.Handler {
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
	return router
}
