package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/identity"
)

// AccountService 提供个人中心与邮箱验证；由 identity.Service 实现。
type AccountService interface {
	Profile(ctx context.Context, token string) (identity.ProfileView, error)
	RequestEmailVerification(ctx context.Context, token, currentPassword, targetEmail string) (identity.PendingVerification, error)
	ConfirmEmailVerification(ctx context.Context, token string, id int64, targetEmail, code string) (identity.ProfileView, error)
}

// WithAccounts 注册个人中心与邮箱验证接口；accounts 为 nil 时保持未注册。
func WithAccounts(accounts AccountService) Option {
	return func(h *handler) {
		if accounts != nil {
			h.accounts = accounts
		}
	}
}

type profileJSON struct {
	AccountID int64        `json:"accountId"`
	Login     string       `json:"login"`
	Name      string       `json:"name"`
	Courses   []courseJSON `json:"courses"`
	Email     *string      `json:"email"`
}

func toProfileJSON(view identity.ProfileView) profileJSON {
	courses := make([]courseJSON, 0, len(view.Courses))
	for _, c := range view.Courses {
		courses = append(courses, courseJSON{CourseID: c.CourseID, CourseName: c.CourseName, Role: c.Role})
	}
	return profileJSON{
		AccountID: view.AccountID,
		Login:     view.Login,
		Name:      view.Name,
		Courses:   courses,
		Email:     view.Email,
	}
}

func (h *handler) profile(w http.ResponseWriter, r *http.Request) {
	view, err := h.accounts.Profile(r.Context(), cookieToken(r))
	if err != nil {
		h.accountError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toProfileJSON(view))
}

func (h *handler) requestEmailVerification(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeError(w, http.StatusForbidden, "ORIGIN_REJECTED", "请求来源不被允许")
		return
	}
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		TargetEmail     string `json:"targetEmail"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.CurrentPassword == "" || strings.TrimSpace(body.TargetEmail) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "请填写当前密码与目标邮箱")
		return
	}
	pending, err := h.accounts.RequestEmailVerification(r.Context(), cookieToken(r), body.CurrentPassword, body.TargetEmail)
	if err != nil {
		h.accountError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, struct {
		VerificationID int64  `json:"verificationId"`
		ExpiresAt      string `json:"expiresAt"`
	}{VerificationID: pending.ID, ExpiresAt: pending.ExpiresAt.UTC().Format(time.RFC3339)})
}

func (h *handler) confirmEmailVerification(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeError(w, http.StatusForbidden, "ORIGIN_REJECTED", "请求来源不被允许")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("verificationId"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "验证请求编号无效")
		return
	}
	var body struct {
		TargetEmail string `json:"targetEmail"`
		Code        string `json:"code"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.TargetEmail) == "" || body.Code == "" {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "请填写目标邮箱与验证码")
		return
	}
	view, err := h.accounts.ConfirmEmailVerification(r.Context(), cookieToken(r), id, body.TargetEmail, body.Code)
	if err != nil {
		h.accountError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toProfileJSON(view))
}

// accountError 把服务错误映射为契约中的状态码与错误码。
func (h *handler) accountError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, identity.ErrSessionInvalid):
		writeError(w, http.StatusUnauthorized, "SESSION_INVALID", "会话已失效，请重新登录")
	case errors.Is(err, identity.ErrSessionRestricted):
		writeError(w, http.StatusForbidden, "SESSION_RESTRICTED", "首次改密完成前不能访问该功能")
	case errors.Is(err, identity.ErrPasswordMismatch):
		writeError(w, http.StatusForbidden, "PASSWORD_MISMATCH", "当前密码不正确")
	case errors.Is(err, identity.ErrEmailInvalid):
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "邮箱地址格式不正确")
	case errors.Is(err, identity.ErrVerificationNotFound):
		writeError(w, http.StatusNotFound, "VERIFICATION_NOT_FOUND", "验证请求不存在，请重新发送验证码")
	case errors.Is(err, identity.ErrVerificationUnavailable):
		writeError(w, http.StatusConflict, "VERIFICATION_UNAVAILABLE", "验证请求已失效或已被使用，请重新发送验证码")
	case errors.Is(err, identity.ErrEmailMismatch):
		writeError(w, http.StatusUnprocessableEntity, "EMAIL_MISMATCH", "目标邮箱与验证请求不一致")
	case errors.Is(err, identity.ErrCodeMismatch):
		writeError(w, http.StatusUnprocessableEntity, "CODE_MISMATCH", "验证码不正确")
	case errors.Is(err, identity.ErrTooFrequent):
		writeError(w, http.StatusTooManyRequests, "TOO_FREQUENT", "请求过于频繁，请稍后重试")
	case errors.Is(err, identity.ErrMailUnavailable):
		writeError(w, http.StatusServiceUnavailable, "MAIL_UNAVAILABLE", "邮件服务暂不可用，请稍后重试，原邮箱保持不变")
	default:
		writeInternal(w)
	}
}
