package httpapi

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/identity"
)

// AccountService 提供个人中心、邮箱验证与自助找回；由 identity.Service 实现。
type AccountService interface {
	Profile(ctx context.Context, token string) (identity.ProfileView, error)
	RequestEmailVerification(ctx context.Context, token string, purpose identity.EmailPurpose, currentPassword, targetEmail string) (identity.PendingVerification, error)
	ConfirmEmailVerification(ctx context.Context, token string, id int64, targetEmail, code, oldCode string) (identity.ProfileView, string, time.Time, error)
	RequestPasswordRecovery(ctx context.Context, source, login string) error
	ConfirmPasswordRecovery(ctx context.Context, login, code, newPassword string) error
}

// WithAccounts 注册个人中心、邮箱验证与找回接口；accounts 为 nil 时保持未注册。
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

// requestEmailVerification 按 purpose 区分激活、改密与换绑，阶段与密码由服务层复核。
func (h *handler) requestEmailVerification(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeError(w, http.StatusForbidden, "ORIGIN_REJECTED", "请求来源不被允许")
		return
	}
	var body struct {
		Purpose         string `json:"purpose"`
		CurrentPassword string `json:"currentPassword"`
		TargetEmail     string `json:"targetEmail"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	purpose := identity.EmailPurpose(strings.TrimSpace(body.Purpose))
	if body.CurrentPassword == "" {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "请填写当前密码")
		return
	}
	switch purpose {
	case identity.EmailActivate, identity.EmailChangeEmail:
		if strings.TrimSpace(body.TargetEmail) == "" {
			writeError(w, http.StatusBadRequest, "INVALID_INPUT", "请填写目标邮箱")
			return
		}
	case identity.EmailChangePassword:
		if strings.TrimSpace(body.TargetEmail) != "" {
			writeError(w, http.StatusBadRequest, "INVALID_INPUT", "改密验证码只发送至已验证邮箱")
			return
		}
	default:
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "验证码用途无效")
		return
	}
	pending, err := h.accounts.RequestEmailVerification(r.Context(), cookieToken(r), purpose,
		body.CurrentPassword, body.TargetEmail)
	if err != nil {
		h.accountError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, struct {
		VerificationID int64  `json:"verificationId"`
		ExpiresAt      string `json:"expiresAt"`
	}{VerificationID: pending.ID, ExpiresAt: pending.ExpiresAt.UTC().Format(time.RFC3339)})
}

// confirmEmailVerification 成功时轮换 Cookie：激活签发普通会话，换绑同样重新登录原会话。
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
		OldCode     string `json:"oldCode"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.TargetEmail) == "" || body.Code == "" {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "请填写目标邮箱与验证码")
		return
	}
	profile, token, expiresAt, err := h.accounts.ConfirmEmailVerification(r.Context(), cookieToken(r),
		id, body.TargetEmail, body.Code, body.OldCode)
	if err != nil {
		h.accountError(w, err)
		return
	}
	setSessionCookie(w, token, expiresAt)
	writeJSON(w, http.StatusOK, toProfileJSON(profile))
}

// requestPasswordRecovery 对格式正确的申请统一返回 202，不披露账号与投递状态。
func (h *handler) requestPasswordRecovery(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeError(w, http.StatusForbidden, "ORIGIN_REJECTED", "请求来源不被允许")
		return
	}
	var body struct {
		Login string `json:"login"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Login) == "" {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "请填写学号或工号")
		return
	}
	// 账号不存在、未激活、限频与投递失败都不改变公开响应。
	_ = h.accounts.RequestPasswordRecovery(r.Context(), clientSource(r), body.Login)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusAccepted, struct{}{})
}

// confirmPasswordRecovery 成功后不签发会话，用户须使用新密码重新登录。
func (h *handler) confirmPasswordRecovery(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeError(w, http.StatusForbidden, "ORIGIN_REJECTED", "请求来源不被允许")
		return
	}
	var body struct {
		Login       string `json:"login"`
		Code        string `json:"code"`
		NewPassword string `json:"newPassword"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Login) == "" || body.Code == "" || body.NewPassword == "" {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "请填写学号或工号、验证码与新密码")
		return
	}
	if err := h.accounts.ConfirmPasswordRecovery(r.Context(), body.Login, body.Code, body.NewPassword); err != nil {
		h.recoveryError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// clientSource 取代理转发的第一段来源地址，用于按来源限频。
func clientSource(r *http.Request) string {
	if forwarded := forwarded(r, "X-Forwarded-For"); forwarded != "" {
		return forwarded
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// accountError 把服务错误映射为契约中的状态码与错误码。
func (h *handler) accountError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, identity.ErrSessionInvalid):
		writeError(w, http.StatusUnauthorized, "SESSION_INVALID", "会话已失效，请重新登录")
	case errors.Is(err, identity.ErrSessionRestricted):
		writeError(w, http.StatusForbidden, "SESSION_RESTRICTED", "首次改密完成前不能访问该功能")
	case errors.Is(err, identity.ErrActivationStage):
		writeError(w, http.StatusConflict, "ACTIVATION_STAGE", "当前激活阶段不支持该操作")
	case errors.Is(err, identity.ErrPasswordMismatch):
		writeError(w, http.StatusForbidden, "PASSWORD_MISMATCH", "当前密码不正确")
	case errors.Is(err, identity.ErrPasswordPolicy):
		writeError(w, http.StatusUnprocessableEntity, "PASSWORD_POLICY", "密码长度需为 8 至 72 个字符且不能全为空白")
	case errors.Is(err, identity.ErrPasswordReused):
		writeError(w, http.StatusUnprocessableEntity, "PASSWORD_REUSED", "新密码不能与当前密码相同")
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

// recoveryError 对找回失败统一返回 422，不区分账号、请求与验证码原因。
func (h *handler) recoveryError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, identity.ErrPasswordPolicy):
		writeError(w, http.StatusUnprocessableEntity, "PASSWORD_POLICY", "密码长度需为 8 至 72 个字符且不能全为空白")
	case errors.Is(err, identity.ErrRecoveryRejected):
		writeError(w, http.StatusUnprocessableEntity, "RECOVERY_REJECTED", "账号或验证码不正确，请重新申请")
	default:
		writeInternal(w)
	}
}
