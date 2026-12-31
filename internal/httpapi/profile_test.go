package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/identity"
)

type fakeAccounts struct {
	profile      identity.ProfileView
	profileErr   error
	pending      identity.PendingVerification
	requestErr   error
	requestedTo  string
	requestedBy  identity.EmailPurpose
	confirmView  identity.ProfileView
	confirmToken string
	confirmErr   error
	oldCode      string
	recoveryErr  error
	recoveryUser string
	recoveryPass string
	confirmRecov error
}

func (f *fakeAccounts) Profile(context.Context, string) (identity.ProfileView, error) {
	return f.profile, f.profileErr
}

func (f *fakeAccounts) RequestEmailVerification(_ context.Context, _ string, purpose identity.EmailPurpose, _, target string) (identity.PendingVerification, error) {
	f.requestedBy = purpose
	f.requestedTo = target
	return f.pending, f.requestErr
}

func (f *fakeAccounts) ConfirmEmailVerification(_ context.Context, _ string, _ int64, _, _, oldCode string) (identity.ProfileView, string, time.Time, error) {
	f.oldCode = oldCode
	return f.confirmView, f.confirmToken, time.Now().UTC().Add(8 * time.Hour), f.confirmErr
}

func (f *fakeAccounts) RequestPasswordRecovery(_ context.Context, source, login string) error {
	f.recoveryUser = source + "|" + login
	return f.recoveryErr
}

func (f *fakeAccounts) ConfirmPasswordRecovery(_ context.Context, login, _, newPassword string) error {
	f.recoveryUser = login
	f.recoveryPass = newPassword
	return f.confirmRecov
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
		restricted.Activation = identity.ActivationPendingEmail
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
			`{"purpose":"change_email","currentPassword":"secret","targetEmail":"new@example.com"}`)))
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
		if accounts.requestedTo != "new@example.com" || accounts.requestedBy != identity.EmailChangeEmail {
			t.Fatalf("purpose not forwarded: %q %q", accounts.requestedTo, accounts.requestedBy)
		}
	})

	t.Run("change password sends only to registered address", func(t *testing.T) {
		accounts := &fakeAccounts{pending: identity.PendingVerification{ID: 8, ExpiresAt: expires}}
		rec := httptest.NewRecorder()
		newAccountHandler(sessions(), accounts).ServeHTTP(rec, withCookie(postJSON("/api/me/email-verifications",
			`{"purpose":"change_password","currentPassword":"secret"}`)))
		if rec.Code != http.StatusAccepted || accounts.requestedBy != identity.EmailChangePassword {
			t.Fatalf("status=%d purpose=%q", rec.Code, accounts.requestedBy)
		}
	})

	t.Run("unknown purpose and missing target rejected", func(t *testing.T) {
		for _, body := range []string{
			`{"purpose":"reset_everything","currentPassword":"secret","targetEmail":"a@b.cn"}`,
			`{"purpose":"activate","currentPassword":"secret"}`,
		} {
			rec := httptest.NewRecorder()
			newAccountHandler(sessions(), &fakeAccounts{}).ServeHTTP(rec, withCookie(postJSON("/api/me/email-verifications", body)))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%s accepted: %d", body, rec.Code)
			}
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
			{"stage conflict", identity.ErrActivationStage, http.StatusConflict, "ACTIVATION_STAGE"},
			{"restricted", identity.ErrSessionRestricted, http.StatusForbidden, "SESSION_RESTRICTED"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				rec := httptest.NewRecorder()
				newAccountHandler(sessions(), &fakeAccounts{requestErr: tc.err}).ServeHTTP(rec,
					withCookie(postJSON("/api/me/email-verifications",
						`{"purpose":"change_email","currentPassword":"secret","targetEmail":"new@example.com"}`)))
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
				`{"purpose":"change_email","currentPassword":"secret","targetEmail":"new@example.com"}`,
				func(r *http.Request) { r.Header.Set("Origin", "https://attacker.invalid") })))
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "ORIGIN_REJECTED") {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		rec = httptest.NewRecorder()
		newAccountHandler(sessions(), &fakeAccounts{}).ServeHTTP(rec,
			withCookie(postJSON("/api/me/email-verifications",
				`{"purpose":"change_email","currentPassword":"secret","targetEmail":"a@b.cn","email":"x@y.cn"}`)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("unknown field accepted: %d", rec.Code)
		}
	})

	t.Run("confirm success rotates session and forwards old code", func(t *testing.T) {
		accounts := &fakeAccounts{confirmView: profileView(), confirmToken: "rotated"}
		rec := httptest.NewRecorder()
		newAccountHandler(sessions(), accounts).ServeHTTP(rec, withCookie(postJSON(
			"/api/me/email-verifications/7/confirm",
			`{"targetEmail":"new@example.com","code":"012345","oldCode":"543210"}`)))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"login":"000101"`) {
			t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
		}
		cookies := rec.Result().Cookies()
		if len(cookies) != 1 || cookies[0].Value != "rotated" {
			t.Fatalf("missing rotated cookie: %+v", cookies)
		}
		if accounts.oldCode != "543210" {
			t.Fatalf("old code not forwarded: %q", accounts.oldCode)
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
			{identity.ErrActivationStage, http.StatusConflict, "ACTIVATION_STAGE"},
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
			if len(rec.Result().Cookies()) != 0 {
				t.Fatal("失败的确认不应签发会话")
			}
		}
	})
}

func TestPasswordRecoveryEndpoints(t *testing.T) {
	t.Run("always 202 for valid input", func(t *testing.T) {
		accounts := &fakeAccounts{recoveryErr: errors.New("内部失败不得暴露")}
		rec := httptest.NewRecorder()
		newAccountHandler(&fakeSessions{}, accounts).ServeHTTP(rec, postJSON(
			"/api/password-recovery", `{"login":"000101"}`,
			func(r *http.Request) { r.RemoteAddr = "203.0.113.9:5555" }))
		if rec.Code != http.StatusAccepted || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("status=%d", rec.Code)
		}
		if accounts.recoveryUser != "203.0.113.9|000101" {
			t.Fatalf("source/login not forwarded: %q", accounts.recoveryUser)
		}
	})

	t.Run("empty login and cross origin rejected", func(t *testing.T) {
		rec := httptest.NewRecorder()
		newAccountHandler(&fakeSessions{}, &fakeAccounts{}).ServeHTTP(rec,
			postJSON("/api/password-recovery", `{"login":"  "}`))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d", rec.Code)
		}
		rec = httptest.NewRecorder()
		newAccountHandler(&fakeSessions{}, &fakeAccounts{}).ServeHTTP(rec,
			postJSON("/api/password-recovery/confirm", `{"login":"000101","code":"012345","newPassword":"next-password"}`,
				func(r *http.Request) { r.Header.Set("Origin", "https://attacker.invalid") }))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("confirm success returns 204 without a session", func(t *testing.T) {
		accounts := &fakeAccounts{}
		rec := httptest.NewRecorder()
		newAccountHandler(&fakeSessions{}, accounts).ServeHTTP(rec, postJSON(
			"/api/password-recovery/confirm", `{"login":"000101","code":"012345","newPassword":"next-password"}`))
		if rec.Code != http.StatusNoContent || len(rec.Result().Cookies()) != 0 {
			t.Fatalf("status=%d cookies=%v", rec.Code, rec.Result().Cookies())
		}
		if accounts.recoveryPass != "next-password" {
			t.Fatalf("password not forwarded: %q", accounts.recoveryPass)
		}
	})

	t.Run("confirm failures map to 422", func(t *testing.T) {
		for _, err := range []error{identity.ErrRecoveryRejected, identity.ErrPasswordPolicy} {
			rec := httptest.NewRecorder()
			newAccountHandler(&fakeSessions{}, &fakeAccounts{confirmRecov: err}).ServeHTTP(rec, postJSON(
				"/api/password-recovery/confirm", `{"login":"000101","code":"012345","newPassword":"next-password"}`))
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		}
	})
}

var _ AccountService = (*fakeAccounts)(nil)
