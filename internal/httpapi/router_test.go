package httpapi

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
)

func TestReadinessRecovery(t *testing.T) {
	var failure error
	handler := NewHandler(func(ctx context.Context) error {
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("missing timeout")
		}
		return failure
	}, nil)
	check := func(path string, status int, body string) {
		t.Helper()
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, httptest.NewRequest("GET", path, nil))
		if rr.Code != status || rr.Body.String() != body {
			t.Fatalf("%s: %d %s", path, rr.Code, rr.Body.String())
		}
	}
	const ok = "{\"status\":\"ok\"}\n"
	check("/readyz", 200, ok)
	failure = errors.New("private connection details")
	check("/readyz", 503, "{\"status\":\"unavailable\"}\n")
	check("/healthz", 200, ok)
	failure = nil
	check("/readyz", 200, ok)
}
