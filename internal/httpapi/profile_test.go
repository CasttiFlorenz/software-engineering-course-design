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

type fakeAccounts struct {
	profile     identity.ProfileView
	profileErr  error
	pending     identity.PendingVerification
	requestErr  error
	confirmView identity.ProfileView
	confirmErr  error
	requestedTo string
}

func (f *fakeAccounts) Profile(context.Context, string) (identity.ProfileView, error) {
	return f.profile, f.profileErr
}

func (f *fakeAccounts) RequestEmailVerification(_ context.Context, _, _, target string) (identity.PendingVerification, error) {
	f.requestedTo = target
	return f.pending, f.requestErr
}

func (f *fakeAccounts) ConfirmEmailVerification(context.Context, string, int64, string, string) (identity.ProfileView, error) {
	return f.confirmView, f.confirmErr
}

func newAccountHandler(sessions SessionService, accounts AccountService) http.Handler {
	return NewHandler(func(context.Context) error { return nil }, sessions, WithAccounts(accounts))
}

func withCookie(r *http.Request) *http.Request {
	r.AddCookie(&http.Cookie{Name: "SESSION", Value: "token"})
	return r
}

func profileView() identity.ProfileView {
	return identity.ProfileView{
		AccountID: 101, Login: "000101", Name: "测试学生",
		Courses: []identity.CourseRole{{CourseID: 12, CourseName: "测试班", Role: "student"}},
	}
}

func TestProfileEndpoint(t *testing.T) {
	t.Run("returns read only fields", func(t *testing.T) {
		accounts := &fakeAccounts{profile: profileView()}
		rec := httptest.NewRecorder()
		newAccountHandler(&fakeSessions{resolveView: ordinaryView()}, accounts).
			ServeHTTP(rec, withCookie(httptest.NewRequest(http.MethodGet, "/api/me", nil)))
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("status=%d", rec.Code)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["login"] != "000101" || body["email"] != nil || len(body["courses"].([]any)) != 1 {
			t.Fatalf("unexpected body: %v", body)
		}
	})

	t.Run("restricted session rejected", func(t *testing.T) {
		restricted := ordinaryView()
		restricted.MustChange = true
		rec := httptest.NewRecorder()
		newAccountHandler(&fakeSessions{resolveView: restricted}, &fakeAccounts{}).
			ServeHTTP(rec, withCookie(httptest.NewRequest(http.MethodGet, "/api/me", nil)))
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "SESSION_RESTRICTED") {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing session", func(t *testing.T) {
		rec := httptest.NewRecorder()
		newAccountHandler(&fakeSessions{resolveErr: identity.ErrSessionInvalid}, &fakeAccounts{}).
			ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/me", nil))
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "SESSION_INVALID") {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
	})
}

func TestEmailVerificationEndpoints(t *testing.T) {
	expires := time.Now().UTC().Add(10 * time.Minute)
	sessions := func() *fakeSessions { return &fakeSessions{resolveView: ordinaryView()} }

	t.Run("request accepted", func(t *testing.T) {
		accounts := &fakeAccounts{pending: identity.PendingVerification{ID: 7, ExpiresAt: expires}}
		rec := httptest.NewRecorder()
		newAccountHandler(sessions(), accounts).ServeHTTP(rec, withCookie(postJSON("/api/me/email-verifications",
			`{"currentPassword":"secret","targetEmail":"new@example.com"}`)))
		if rec.Code != http.StatusAccepted {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["verificationId"] != float64(7) || body["expiresAt"] == "" {
			t.Fatalf("unexpected body: %v", body)
		}
		if accounts.requestedTo != "new@example.com" {
			t.Fatalf("target not forwarded: %q", accounts.requestedTo)
		}
	})

	t.Run("rejections map to contract codes", func(t *testing.T) {
		cases := []struct {
			name   string
			err    error
			status int
			code   string
		}{
			{"wrong password", identity.ErrPasswordMismatch, http.StatusForbidden, "PASSWORD_MISMATCH"},
			{"invalid email", identity.ErrEmailInvalid, http.StatusBadRequest, "INVALID_INPUT"},
			{"too frequent", identity.ErrTooFrequent, http.StatusTooManyRequests, "TOO_FREQUENT"},
			{"mail unavailable", identity.ErrMailUnavailable, http.StatusServiceUnavailable, "MAIL_UNAVAILABLE"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				rec := httptest.NewRecorder()
				newAccountHandler(sessions(), &fakeAccounts{requestErr: tc.err}).ServeHTTP(rec,
					withCookie(postJSON("/api/me/email-verifications",
						`{"currentPassword":"secret","targetEmail":"new@example.com"}`)))
				if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.code) {
					t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
				}
			})
		}
	})

	t.Run("cross origin and unknown fields rejected", func(t *testing.T) {
		rec := httptest.NewRecorder()
		newAccountHandler(sessions(), &fakeAccounts{}).ServeHTTP(rec,
			withCookie(postJSON("/api/me/email-verifications",
				`{"currentPassword":"secret","targetEmail":"new@example.com"}`,
				func(r *http.Request) { r.Header.Set("Origin", "https://attacker.invalid") })))
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "ORIGIN_REJECTED") {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		rec = httptest.NewRecorder()
		newAccountHandler(sessions(), &fakeAccounts{}).ServeHTTP(rec,
			withCookie(postJSON("/api/me/email-verifications",
				`{"currentPassword":"secret","targetEmail":"a@b.cn","email":"x@y.cn"}`)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("unknown field accepted: %d", rec.Code)
		}
	})

	t.Run("confirm success and failures", func(t *testing.T) {
		accounts := &fakeAccounts{confirmView: profileView()}
		rec := httptest.NewRecorder()
		newAccountHandler(sessions(), accounts).ServeHTTP(rec, withCookie(postJSON(
			"/api/me/email-verifications/7/confirm", `{"targetEmail":"new@example.com","code":"012345"}`)))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"login":"000101"`) {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}

		badPath := httptest.NewRecorder()
		newAccountHandler(sessions(), accounts).ServeHTTP(badPath, withCookie(postJSON(
			"/api/me/email-verifications/abc/confirm", `{"targetEmail":"new@example.com","code":"012345"}`)))
		if badPath.Code != http.StatusBadRequest {
			t.Fatalf("invalid id accepted: %d", badPath.Code)
		}

		cases := []struct {
			err    error
			status int
			code   string
		}{
			{identity.ErrVerificationNotFound, http.StatusNotFound, "VERIFICATION_NOT_FOUND"},
			{identity.ErrVerificationUnavailable, http.StatusConflict, "VERIFICATION_UNAVAILABLE"},
			{identity.ErrEmailMismatch, http.StatusUnprocessableEntity, "EMAIL_MISMATCH"},
			{identity.ErrCodeMismatch, http.StatusUnprocessableEntity, "CODE_MISMATCH"},
		}
		for _, tc := range cases {
			rec := httptest.NewRecorder()
			newAccountHandler(sessions(), &fakeAccounts{confirmErr: tc.err}).ServeHTTP(rec, withCookie(postJSON(
				"/api/me/email-verifications/7/confirm", `{"targetEmail":"new@example.com","code":"012345"}`)))
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.code) {
				t.Fatalf("%d %s", rec.Code, rec.Body.String())
			}
		}
	})
}

var _ AccountService = (*fakeAccounts)(nil)
