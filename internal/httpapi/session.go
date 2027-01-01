package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/identity"
)

const (
	sessionCookie = "SESSION"
	maxBodyBytes  = 64 << 10
)

// SessionService 由 identity.Service 实现，测试可替换为内存实现。
type SessionService interface {
	Login(ctx context.Context, login, password, previousToken string) (string, identity.SessionView, error)
	Resolve(ctx context.Context, token string) (identity.SessionView, error)
	ChangePassword(ctx context.Context, token, current, next string, verification *identity.PasswordVerification) (string, identity.SessionView, error)
	Logout(ctx context.Context, token string) error
}

type sessionContextKey struct{}

// SessionFrom 供后续业务处理器读取已核验的会话，避免重复查询。
func SessionFrom(ctx context.Context) (identity.SessionView, bool) {
	view, ok := ctx.Value(sessionContextKey{}).(identity.SessionView)
	return view, ok
}

type courseJSON struct {
	CourseID             int64  `json:"courseId"`
	CourseName           string `json:"courseName"`
	Role                 string `json:"role"`
	CanManageAssignments bool   `json:"canManageAssignments"`
}

func toCoursesJSON(roles []identity.CourseRole) []courseJSON {
	courses := make([]courseJSON, 0, len(roles))
	for _, c := range roles {
		courses = append(courses, courseJSON{
			CourseID: c.CourseID, CourseName: c.CourseName, Role: c.Role,
			CanManageAssignments: c.CanManageAssignments,
		})
	}
	return courses
}

// sessionJSON 用指针区分受限会话：受限时只输出激活阶段、改密标记与到期时间。
// mustChangePassword 仅为兼容旧客户端保留，客户端以 activationState 判定阶段。
type sessionJSON struct {
	MustChangePassword bool          `json:"mustChangePassword"`
	ActivationState    string        `json:"activationState"`
	ExpiresAt          string        `json:"expiresAt"`
	AccountID          *int64        `json:"accountId,omitempty"`
	Name               string        `json:"name,omitempty"`
	Login              string        `json:"login,omitempty"`
	Courses            *[]courseJSON `json:"courses,omitempty"`
}

func viewJSON(view identity.SessionView) sessionJSON {
	out := sessionJSON{
		MustChangePassword: view.Activation == identity.ActivationMustChange,
		ActivationState:    string(view.Activation),
		ExpiresAt:          view.ExpiresAt.UTC().Format(time.RFC3339),
	}
	if view.Restricted() {
		return out
	}
	courses := toCoursesJSON(view.Courses)
	out.AccountID = &view.AccountID
	out.Name = view.Name
	out.Login = view.Login
	out.Courses = &courses
	return out
}

func (h *handler) login(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeError(w, http.StatusForbidden, "ORIGIN_REJECTED", "请求来源不被允许")
		return
	}
	var body struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.Login) == "" || body.Password == "" {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "请填写学号或工号与密码")
		return
	}
	token, view, err := h.sessions.Login(r.Context(), body.Login, body.Password, cookieToken(r))
	if errors.Is(err, identity.ErrInvalidCredentials) {
		writeError(w, http.StatusUnauthorized, "AUTH_FAILED", "账号或密码不正确")
		return
	}
	if err != nil {
		writeInternal(w)
		return
	}
	setSessionCookie(w, token, view.ExpiresAt)
	writeJSON(w, http.StatusOK, viewJSON(view))
}

func (h *handler) currentSession(w http.ResponseWriter, r *http.Request) {
	view, ok := h.session(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, viewJSON(view))
}

func (h *handler) logout(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeError(w, http.StatusForbidden, "ORIGIN_REJECTED", "请求来源不被允许")
		return
	}
	if err := h.sessions.Logout(r.Context(), cookieToken(r)); err != nil {
		writeInternal(w)
		return
	}
	clearSessionCookie(w)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) changePassword(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeError(w, http.StatusForbidden, "ORIGIN_REJECTED", "请求来源不被允许")
		return
	}
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
		VerificationID  int64  `json:"verificationId"`
		Code            string `json:"code"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.CurrentPassword == "" || body.NewPassword == "" {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "请填写当前密码与新密码")
		return
	}
	if (body.VerificationID > 0) != (body.Code != "") {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "验证码与验证请求编号必须同时提交")
		return
	}
	var verification *identity.PasswordVerification
	if body.VerificationID > 0 {
		verification = &identity.PasswordVerification{ID: body.VerificationID, Code: body.Code}
	}
	token, view, err := h.sessions.ChangePassword(r.Context(), cookieToken(r),
		body.CurrentPassword, body.NewPassword, verification)
	if err != nil {
		h.accountError(w, err)
		return
	}
	setSessionCookie(w, token, view.ExpiresAt)
	writeJSON(w, http.StatusOK, viewJSON(view))
}

// session 解析 Cookie；失败时已写入 401。
func (h *handler) session(w http.ResponseWriter, r *http.Request) (identity.SessionView, bool) {
	view, err := h.sessions.Resolve(r.Context(), cookieToken(r))
	if errors.Is(err, identity.ErrSessionInvalid) {
		writeError(w, http.StatusUnauthorized, "SESSION_INVALID", "会话已失效，请重新登录")
		return identity.SessionView{}, false
	}
	if err != nil {
		writeInternal(w)
		return identity.SessionView{}, false
	}
	return view, true
}

// ordinaryOnly 是业务入口的统一前置：受限会话只能改密或退出。
func (h *handler) ordinaryOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		view, ok := h.session(w, r)
		if !ok {
			return
		}
		if view.Restricted() {
			writeError(w, http.StatusForbidden, "SESSION_RESTRICTED", "完成激活前不能访问该功能")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), sessionContextKey{}, view)))
	}
}

func cookieToken(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func setSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt.UTC(),
		MaxAge:   int(time.Until(expiresAt).Seconds()),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0).UTC(),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

// sameOrigin 校验写操作来源。没有 Origin 的请求来自非浏览器客户端，交由 Cookie 认证约束。
// Nginx 反向代理会把 Host 改写为上游地址，因此优先采用代理转发的原始协议与主机。
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if proto := forwarded(r, "X-Forwarded-Proto"); proto != "" {
		scheme = proto
	}
	host := r.Host
	if forwardedHost := forwarded(r, "X-Forwarded-Host"); forwardedHost != "" {
		host = forwardedHost
	}
	return origin == scheme+"://"+host
}

// forwarded 取代理头中的第一段，兼容多级代理的逗号分隔列表。
func forwarded(r *http.Request, header string) string {
	value := r.Header.Get(header)
	if index := strings.IndexByte(value, ','); index >= 0 {
		value = value[:index]
	}
	return strings.TrimSpace(value)
}

// decodeJSON 限制报文大小并拒绝未知字段，避免客户端误传可写字段。
func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	if contentType := r.Header.Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "请求内容必须为 JSON")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "请求格式有误")
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "INVALID_INPUT", "请求只能包含一个 JSON 对象")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}{Code: code, Message: message})
}

func writeInternal(w http.ResponseWriter) {
	writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "服务暂时不可用，请稍后重试")
}
