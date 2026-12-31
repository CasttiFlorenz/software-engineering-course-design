package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/identity"
)

type fakeSessions struct {
	loginToken    string
	loginView     identity.SessionView
	loginErr      error
	resolveView   identity.SessionView
	resolveErr    error
	changeToken   string
	changeView    identity.SessionView
	changeErr     error
	verification  *identity.PasswordVerification
	logoutErr     error
	previousToken string
	loggedOut     int
}

func (f *fakeSessions) Login(_ context.Context, _, _, previous string) (string, identity.SessionView, error) {
	f.previousToken = previous
	return f.loginToken, f.loginView, f.loginErr
}

func (f *fakeSessions) Resolve(context.Context, string) (identity.SessionView, error) {
	return f.resolveView, f.resolveErr
}

func (f *fakeSessions) ChangePassword(_ context.Context, _, _, _ string, verification *identity.PasswordVerification) (string, identity.SessionView, error) {
	f.verification = verification
	return f.changeToken, f.changeView, f.changeErr
}

func (f *fakeSessions) Logout(context.Context, string) error {
	f.loggedOut++
	return f.logoutErr
}

func newTestHandler(sessions SessionService) http.Handler {
	return NewHandler(func(context.Context) error { return nil }, sessions)
}

func ordinaryView() identity.SessionView {
	expires := time.Now().UTC().Add(8 * time.Hour)
	return identity.SessionView{
		AccountID: 101, Login: "000101", Name: "测试学生", ExpiresAt: expires,
		Activation: identity.ActivationActive,
		Courses:    []identity.CourseRole{{CourseID: 12, CourseName: "测试班", Role: "student"}},
	}
}

func postJSON(path, body string, extra ...func(*http.Request)) *http.Request {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for _, apply := range extra {
		apply(req)
	}
	return req
}

func TestLoginShapesAndCookie(t *testing.T) {
	t.Run("ordinary", func(t *testing.T) {
		fake := &fakeSessions{loginToken: "token-1", loginView: ordinaryView()}
		handler := newTestHandler(fake)
		req := postJSON("/api/session", `{"login":"000101","password":"secret"}`,
			func(r *http.Request) { r.AddCookie(&http.Cookie{Name: "SESSION", Value: "old"}) })
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("status=%d cache=%q", rec.Code, rec.Header().Get("Cache-Control"))
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["mustChangePassword"] != false || body["activationState"] != "active" ||
			body["accountId"] != float64(101) || body["login"] != "000101" {
			t.Fatalf("unexpected body: %v", body)
		}
		cookies := rec.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatalf("want one cookie, got %d", len(cookies))
		}
		cookie := cookies[0]
		if cookie.Name != "SESSION" || cookie.Value != "token-1" || !cookie.HttpOnly ||
			!cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.MaxAge <= 0 {
			t.Fatalf("unexpected cookie: %+v", cookie)
		}
		if fake.previousToken != "old" {
			t.Fatal("login must rotate the current cookie session")
		}
	})

	t.Run("restricted hides identity", func(t *testing.T) {
		fake := &fakeSessions{loginToken: "token-2", loginView: identity.SessionView{
			AccountID: 101, Login: "000101", Name: "测试学生", Activation: identity.ActivationMustChange,
			ExpiresAt: time.Now().UTC().Add(8 * time.Hour),
		}}
		rec := httptest.NewRecorder()
		newTestHandler(fake).ServeHTTP(rec, postJSON("/api/session", `{"login":"000101","password":"temp"}`))
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusOK || len(body) != 3 || body["mustChangePassword"] != true ||
			body["activationState"] != "must_change" {
			t.Fatalf("restricted body leaked fields: %v", body)
		}
	})

	t.Run("pending email hides identity", func(t *testing.T) {
		fake := &fakeSessions{loginToken: "token-3", loginView: identity.SessionView{
			Activation: identity.ActivationPendingEmail, ExpiresAt: time.Now().UTC().Add(8 * time.Hour),
		}}
		rec := httptest.NewRecorder()
		newTestHandler(fake).ServeHTTP(rec, postJSON("/api/session", `{"login":"000101","password":"next"}`))
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusOK || len(body) != 3 || body["mustChangePassword"] != false ||
			body["activationState"] != "pending_email" {
			t.Fatalf("pending body leaked fields: %v", body)
		}
	})

	t.Run("invalid credentials are uniform", func(t *testing.T) {
		fake := &fakeSessions{loginErr: identity.ErrInvalidCredentials}
		rec := httptest.NewRecorder()
		newTestHandler(fake).ServeHTTP(rec, postJSON("/api/session", `{"login":"000101","password":"bad"}`))
		if rec.Code != http.StatusUnauthorized || len(rec.Result().Cookies()) != 0 {
			t.Fatalf("status=%d cookies=%v", rec.Code, rec.Result().Cookies())
		}
		if !strings.Contains(rec.Body.String(), "AUTH_FAILED") {
			t.Fatalf("unexpected body: %s", rec.Body.String())
		}
	})

	t.Run("rejects unknown fields and cross origin", func(t *testing.T) {
		rec := httptest.NewRecorder()
		newTestHandler(&fakeSessions{}).ServeHTTP(rec,
			postJSON("/api/session", `{"login":"000101","password":"x","role":"teacher"}`))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("unknown field accepted: %d", rec.Code)
		}
		req := postJSON("/api/session", `{"login":"000101","password":"x"}`,
			func(r *http.Request) { r.Header.Set("Origin", "https://attacker.invalid") })
		rec = httptest.NewRecorder()
		newTestHandler(&fakeSessions{}).ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "ORIGIN_REJECTED") {
			t.Fatalf("cross origin accepted: %d %s", rec.Code, rec.Body.String())
		}
	})
}

func TestCurrentSessionAndLogout(t *testing.T) {
	t.Run("missing session", func(t *testing.T) {
		fake := &fakeSessions{resolveErr: identity.ErrSessionInvalid}
		rec := httptest.NewRecorder()
		newTestHandler(fake).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/session", nil))
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "SESSION_INVALID") {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("refresh returns courses", func(t *testing.T) {
		fake := &fakeSessions{resolveView: ordinaryView()}
		req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
		req.AddCookie(&http.Cookie{Name: "SESSION", Value: "token"})
		rec := httptest.NewRecorder()
		newTestHandler(fake).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "测试班") {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("logout is idempotent and clears cookie", func(t *testing.T) {
		fake := &fakeSessions{}
		for range 2 {
			req := httptest.NewRequest(http.MethodDelete, "/api/session", nil)
			req.AddCookie(&http.Cookie{Name: "SESSION", Value: "token"})
			rec := httptest.NewRecorder()
			newTestHandler(fake).ServeHTTP(rec, req)
			if rec.Code != http.StatusNoContent {
				t.Fatalf("status=%d", rec.Code)
			}
			cookies := rec.Result().Cookies()
			if len(cookies) != 1 || cookies[0].MaxAge >= 0 || cookies[0].Value != "" {
				t.Fatalf("cookie not cleared: %+v", cookies)
			}
		}
		if fake.loggedOut != 2 {
			t.Fatalf("logout calls=%d", fake.loggedOut)
		}
	})
}

func TestChangePassword(t *testing.T) {
	put := func(body string) *http.Request {
		req := httptest.NewRequest(http.MethodPut, "/api/me/password", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "SESSION", Value: "token"})
		return req
	}

	cases := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"session expired", identity.ErrSessionInvalid, http.StatusUnauthorized, "SESSION_INVALID"},
		{"pending cannot change", identity.ErrSessionRestricted, http.StatusForbidden, "SESSION_RESTRICTED"},
		{"wrong current", identity.ErrPasswordMismatch, http.StatusForbidden, "PASSWORD_MISMATCH"},
		{"policy", identity.ErrPasswordPolicy, http.StatusUnprocessableEntity, "PASSWORD_POLICY"},
		{"reused", identity.ErrPasswordReused, http.StatusUnprocessableEntity, "PASSWORD_REUSED"},
		{"wrong code", identity.ErrCodeMismatch, http.StatusUnprocessableEntity, "CODE_MISMATCH"},
		{"stale verification", identity.ErrVerificationUnavailable, http.StatusConflict, "VERIFICATION_UNAVAILABLE"},
		{"missing verification", identity.ErrVerificationNotFound, http.StatusNotFound, "VERIFICATION_NOT_FOUND"},
		{"too frequent", identity.ErrTooFrequent, http.StatusTooManyRequests, "TOO_FREQUENT"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			newTestHandler(&fakeSessions{changeErr: tc.err}).ServeHTTP(rec,
				put(`{"currentPassword":"temp","newPassword":"next-password"}`))
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.code) {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if len(rec.Result().Cookies()) != 0 {
				t.Fatal("failed change must not issue a session")
			}
		})
	}

	t.Run("success rotates the cookie", func(t *testing.T) {
		fake := &fakeSessions{changeToken: "new-token", changeView: ordinaryView()}
		rec := httptest.NewRecorder()
		newTestHandler(fake).ServeHTTP(rec, put(`{"currentPassword":"temp","newPassword":"next-password"}`))
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		cookies := rec.Result().Cookies()
		if len(cookies) != 1 || cookies[0].Value != "new-token" {
			t.Fatalf("unexpected cookies: %+v", cookies)
		}
		if fake.verification != nil {
			t.Fatal("首次改密不应提交验证码")
		}
	})

	t.Run("daily change forwards the verification", func(t *testing.T) {
		fake := &fakeSessions{changeToken: "new-token", changeView: ordinaryView()}
		rec := httptest.NewRecorder()
		newTestHandler(fake).ServeHTTP(rec, put(
			`{"currentPassword":"temp","newPassword":"next-password","verificationId":9,"code":"012345"}`))
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		if fake.verification == nil || fake.verification.ID != 9 || fake.verification.Code != "012345" {
			t.Fatalf("verification not forwarded: %+v", fake.verification)
		}
	})

	t.Run("incomplete verification is rejected", func(t *testing.T) {
		rec := httptest.NewRecorder()
		newTestHandler(&fakeSessions{}).ServeHTTP(rec, put(
			`{"currentPassword":"temp","newPassword":"next-password","verificationId":9}`))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})
}

func TestRestrictedSessionCannotReachBusinessHandlers(t *testing.T) {
	fake := &fakeSessions{resolveView: identity.SessionView{
		AccountID: 101, Login: "000101", Name: "测试学生", Activation: identity.ActivationMustChange,
		ExpiresAt: time.Now().UTC().Add(8 * time.Hour),
	}}
	h := &handler{sessions: fake}
	called := false
	guard := h.ordinaryOnly(func(http.ResponseWriter, *http.Request) { called = true })

	req := httptest.NewRequest(http.MethodGet, "/api/assignments/1", nil)
	req.AddCookie(&http.Cookie{Name: "SESSION", Value: "token"})
	rec := httptest.NewRecorder()
	guard(rec, req)
	if rec.Code != http.StatusForbidden || called || !strings.Contains(rec.Body.String(), "SESSION_RESTRICTED") {
		t.Fatalf("restricted session reached handler: %d %s", rec.Code, rec.Body.String())
	}

	fake.resolveView.Activation = identity.ActivationActive
	fake.resolveView.Courses = []identity.CourseRole{{CourseID: 12, CourseName: "测试班", Role: "student"}}
	rec = httptest.NewRecorder()
	guard(rec, req)
	if !called || rec.Code != http.StatusOK {
		t.Fatalf("ordinary session blocked: %d", rec.Code)
	}
}

// TestSameOriginBehindReverseProxy 覆盖 Nginx 反向代理场景：上游看到的主机与协议
// 与浏览器 Origin 不一致，必须按代理转发的原始值比较，避免误拒正常请求。
func TestSameOriginBehindReverseProxy(t *testing.T) {
	login := func(apply func(*http.Request)) int {
		rec := httptest.NewRecorder()
		newTestHandler(&fakeSessions{loginToken: "t", loginView: ordinaryView()}).ServeHTTP(rec,
			postJSON("/api/session", `{"login":"000101","password":"secret"}`, apply))
		return rec.Code
	}

	cases := []struct {
		name string
		edit func(*http.Request)
		want int
	}{
		{"direct same origin", func(r *http.Request) {
			r.Host = "127.0.0.1:8080"
			r.Header.Set("Origin", "http://127.0.0.1:8080")
		}, http.StatusOK},
		{"no origin is allowed", func(r *http.Request) {
			r.Host = "api:8080"
		}, http.StatusOK},
		{"proxied http", func(r *http.Request) {
			r.Host = "api:8080"
			r.Header.Set("Origin", "http://127.0.0.1:8080")
			r.Header.Set("X-Forwarded-Host", "127.0.0.1:8080")
			r.Header.Set("X-Forwarded-Proto", "http")
		}, http.StatusOK},
		{"proxied https", func(r *http.Request) {
			r.Host = "api:8080"
			r.Header.Set("Origin", "https://yangai.example.com")
			r.Header.Set("X-Forwarded-Host", "yangai.example.com")
			r.Header.Set("X-Forwarded-Proto", "https")
		}, http.StatusOK},
		{"first hop of forwarded list", func(r *http.Request) {
			r.Host = "api:8080"
			r.Header.Set("Origin", "https://yangai.example.com")
			r.Header.Set("X-Forwarded-Host", "yangai.example.com, inner:8080")
			r.Header.Set("X-Forwarded-Proto", "https, http")
		}, http.StatusOK},
		{"forwarded host mismatch", func(r *http.Request) {
			r.Host = "api:8080"
			r.Header.Set("Origin", "https://attacker.invalid")
			r.Header.Set("X-Forwarded-Host", "yangai.example.com")
			r.Header.Set("X-Forwarded-Proto", "https")
		}, http.StatusForbidden},
		{"forwarded proto mismatch", func(r *http.Request) {
			r.Host = "api:8080"
			r.Header.Set("Origin", "http://yangai.example.com")
			r.Header.Set("X-Forwarded-Host", "yangai.example.com")
			r.Header.Set("X-Forwarded-Proto", "https")
		}, http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := login(tc.edit); got != tc.want {
				t.Fatalf("status=%d want %d", got, tc.want)
			}
		})
	}
}

var _ SessionService = (*fakeSessions)(nil)
