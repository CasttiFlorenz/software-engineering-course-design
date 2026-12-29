// Package identity 实现账号登录、会话解析、首次改密与退出。
package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

const (
	// 会话有效期与服务端撤销是「退出后旧凭证不可用」的依据。
	SessionTTL = 8 * time.Hour
	// bcrypt 只接受不超过 72 字节的输入，下限沿用常规口令要求。
	MinPasswordBytes = 8
	MaxPasswordBytes = 72
)

var (
	ErrInvalidCredentials = errors.New("账号或密码不正确")
	ErrSessionInvalid     = errors.New("会话已失效")
	ErrPasswordMismatch   = errors.New("当前密码不正确")
	ErrPasswordPolicy     = errors.New("新密码不符合规则")
	ErrPasswordReused     = errors.New("新密码与当前密码相同")
)

// DB 由 pgxpool.Pool 或 pgx.Conn 满足，便于集成测试直接使用单连接。
type DB interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type CourseRole struct {
	CourseID   int64
	CourseName string
	Role       string
}

// SessionView 是会话接口对外暴露的白名单字段。
// MustChange 为真时不返回账号与课程，受限会话只能查会话、改密或退出。
type SessionView struct {
	AccountID  int64
	Login      string
	Name       string
	Courses    []CourseRole
	MustChange bool
	ExpiresAt  time.Time
}

type Service struct {
	db     DB
	now    func() time.Time
	mail   Mailer
	policy MailPolicy
}

func New(db DB) *Service {
	return &Service{
		db:     db,
		now:    func() time.Time { return time.Now().UTC() },
		policy: MailPolicy{TTL: DefaultVerificationTTL, Interval: DefaultSendInterval, MaxAttempts: DefaultMaxAttempts},
	}
}

// dummyHash 让不存在的账号也执行一次 bcrypt 比较，避免按响应时间枚举账号。
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("unused-placeholder"), bcrypt.MinCost)

// Login 校验启用状态与凭据，轮换当前 Cookie 指向的旧会话后签发新会话。
func (s *Service) Login(ctx context.Context, login, password, previousToken string) (string, SessionView, error) {
	var (
		id                 int64
		name, hash         string
		active, mustChange bool
	)
	err := s.db.QueryRow(ctx,
		`SELECT id, name, password_hash, active, must_change FROM accounts WHERE login=$1`, login).
		Scan(&id, &name, &hash, &active, &mustChange)
	if errors.Is(err, pgx.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
		return "", SessionView{}, ErrInvalidCredentials
	}
	if err != nil {
		return "", SessionView{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil || !active {
		return "", SessionView{}, ErrInvalidCredentials
	}

	token, expiresAt, err := s.issue(ctx, id, mustChange, previousToken)
	if err != nil {
		return "", SessionView{}, err
	}
	view := SessionView{AccountID: id, Login: login, Name: name, MustChange: mustChange, ExpiresAt: expiresAt}
	if mustChange {
		// 受限会话不携带身份与课程，避免任何调用方误用。
		return token, SessionView{MustChange: true, ExpiresAt: expiresAt}, nil
	}
	if view.Courses, err = s.courses(ctx, id); err != nil {
		return "", SessionView{}, err
	}
	return token, view, nil
}

// Resolve 按令牌摘要恢复会话，并重新检查账号启用、撤销与到期。
func (s *Service) Resolve(ctx context.Context, token string) (SessionView, error) {
	if token == "" {
		return SessionView{}, ErrSessionInvalid
	}
	var (
		view                   SessionView
		restricted, mustChange bool
	)
	err := s.db.QueryRow(ctx, `SELECT s.account_id, a.login, a.name, s.restricted, a.must_change, s.expires_at
        FROM sessions s JOIN accounts a ON a.id=s.account_id
        WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at > now() AND a.active`,
		digest(token)).Scan(&view.AccountID, &view.Login, &view.Name, &restricted, &mustChange, &view.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return SessionView{}, ErrSessionInvalid
	}
	if err != nil {
		return SessionView{}, err
	}
	// 账号标记优先：即使旧会话未标记受限，首次改密未完成仍按受限处理。
	view.MustChange = restricted || mustChange
	if view.MustChange {
		return SessionView{MustChange: true, ExpiresAt: view.ExpiresAt}, nil
	}
	if view.Courses, err = s.courses(ctx, view.AccountID); err != nil {
		return SessionView{}, err
	}
	return view, nil
}

// ChangePassword 接受受限或普通会话。成功后清除首次标记、撤销该账号全部旧会话并签发普通会话。
func (s *Service) ChangePassword(ctx context.Context, token, current, next string) (string, SessionView, error) {
	if token == "" {
		return "", SessionView{}, ErrSessionInvalid
	}
	if err := CheckPassword(next); err != nil {
		// 先校验规则，但仍要确认当前密码，避免把规则校验变成账号探测。
		if resolveErr := s.touch(ctx, token); resolveErr != nil {
			return "", SessionView{}, resolveErr
		}
		return "", SessionView{}, err
	}
	if current == next {
		if err := s.touch(ctx, token); err != nil {
			return "", SessionView{}, err
		}
		return "", SessionView{}, ErrPasswordReused
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", SessionView{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var (
		accountID int64
		hash      string
	)
	err = tx.QueryRow(ctx, `SELECT a.id, a.password_hash FROM sessions s JOIN accounts a ON a.id=s.account_id
        WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at > now() AND a.active
        FOR UPDATE OF a`, digest(token)).Scan(&accountID, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", SessionView{}, ErrSessionInvalid
	}
	if err != nil {
		return "", SessionView{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(current)) != nil {
		return "", SessionView{}, ErrPasswordMismatch
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(next)) == nil {
		return "", SessionView{}, ErrPasswordReused
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	if err != nil {
		return "", SessionView{}, err
	}
	if _, err := tx.Exec(ctx, "UPDATE accounts SET password_hash=$2, must_change=false WHERE id=$1",
		accountID, string(newHash)); err != nil {
		return "", SessionView{}, err
	}
	// 撤销全部旧会话，含当前受限会话与同账号其他设备。
	if _, err := tx.Exec(ctx, "UPDATE sessions SET revoked_at=now() WHERE account_id=$1 AND revoked_at IS NULL",
		accountID); err != nil {
		return "", SessionView{}, err
	}
	raw, newToken, expiresAt, err := s.newToken()
	if err != nil {
		return "", SessionView{}, err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO sessions(token_hash, account_id, restricted, expires_at) VALUES ($1,$2,false,$3)",
		raw, accountID, expiresAt); err != nil {
		return "", SessionView{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", SessionView{}, err
	}

	view := SessionView{AccountID: accountID, MustChange: false, ExpiresAt: expiresAt}
	if err := s.db.QueryRow(ctx, "SELECT login, name FROM accounts WHERE id=$1", accountID).
		Scan(&view.Login, &view.Name); err != nil {
		return "", SessionView{}, err
	}
	if view.Courses, err = s.courses(ctx, accountID); err != nil {
		return "", SessionView{}, err
	}
	return newToken, view, nil
}

// Logout 撤销当前会话。重复退出不报错，便于调用方始终返回 204。
func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	_, err := s.db.Exec(ctx, "UPDATE sessions SET revoked_at=now() WHERE token_hash=$1 AND revoked_at IS NULL",
		digest(token))
	return err
}

// CheckPassword 返回 ErrPasswordPolicy 时，调用方应按 422 拒绝且不改变任何数据。
func CheckPassword(password string) error {
	if len(password) < MinPasswordBytes || len(password) > MaxPasswordBytes {
		return ErrPasswordPolicy
	}
	if strings.TrimSpace(password) == "" {
		return ErrPasswordPolicy
	}
	return nil
}

// touch 只确认会话可用，用于在拒绝新密码前仍验证当前登录状态。
func (s *Service) touch(ctx context.Context, token string) error {
	_, err := s.Resolve(ctx, token)
	return err
}

func (s *Service) issue(ctx context.Context, accountID int64, restricted bool, previousToken string) (string, time.Time, error) {
	raw, token, expiresAt, err := s.newToken()
	if err != nil {
		return "", time.Time{}, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", time.Time{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if previousToken != "" {
		if _, err := tx.Exec(ctx,
			"UPDATE sessions SET revoked_at=now() WHERE token_hash=$1 AND revoked_at IS NULL", digest(previousToken)); err != nil {
			return "", time.Time{}, err
		}
	}
	if _, err := tx.Exec(ctx, "INSERT INTO sessions(token_hash, account_id, restricted, expires_at) VALUES ($1,$2,$3,$4)",
		raw, accountID, restricted, expiresAt); err != nil {
		return "", time.Time{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", time.Time{}, err
	}
	return token, expiresAt, nil
}

// newToken 返回入库的令牌摘要、下发给浏览器的明文令牌和到期时间。
func (s *Service) newToken() (sum []byte, token string, expiresAt time.Time, err error) {
	secret := make([]byte, 32)
	if _, err = rand.Read(secret); err != nil {
		return nil, "", time.Time{}, err
	}
	token = base64.RawURLEncoding.EncodeToString(secret)
	return digest(token), token, s.now().Add(SessionTTL), nil
}

func (s *Service) courses(ctx context.Context, accountID int64) ([]CourseRole, error) {
	rows, err := s.db.Query(ctx, `SELECT c.id, c.name, m.role FROM course_members m
        JOIN courses c ON c.id=m.course_id
        WHERE m.account_id=$1 AND m.active ORDER BY c.id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]CourseRole, 0)
	for rows.Next() {
		var item CourseRole
		if err := rows.Scan(&item.CourseID, &item.CourseName, &item.Role); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func digest(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
