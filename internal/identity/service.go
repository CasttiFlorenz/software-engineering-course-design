// Package identity 实现账号登录、会话解析、激活阶段与密码变更。
package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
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
	ErrActivationStage    = errors.New("当前激活阶段不支持该操作")
)

// ActivationState 是账号激活进度，服务端每次请求都从账号记录复核。
type ActivationState string

const (
	ActivationMustChange   ActivationState = "must_change"
	ActivationPendingEmail ActivationState = "pending_email"
	ActivationActive       ActivationState = "active"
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
// 只有 active 阶段返回账号与课程；受限会话只能查会话、本阶段激活操作或退出。
type SessionView struct {
	AccountID  int64
	Login      string
	Name       string
	Courses    []CourseRole
	Activation ActivationState
	ExpiresAt  time.Time
}

// Restricted 表示会话未进入 active 阶段。
func (v SessionView) Restricted() bool { return v.Activation != ActivationActive }

type Service struct {
	db       DB
	now      func() time.Time
	mail     Mailer
	policy   MailPolicy
	throttle *keyThrottle
}

func New(db DB) *Service {
	return &Service{
		db:       db,
		now:      func() time.Time { return time.Now().UTC() },
		policy:   MailPolicy{TTL: DefaultVerificationTTL, Interval: DefaultSendInterval, MaxAttempts: DefaultMaxAttempts},
		throttle: newKeyThrottle(DefaultRecoveryInterval, 4096),
	}
}

// dummyHash 让不存在的账号也执行一次 bcrypt 比较，避免按响应时间枚举账号。
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("unused-placeholder"), bcrypt.MinCost)

// Login 校验启用状态与凭据，轮换当前 Cookie 指向的旧会话后按激活阶段签发会话。
func (s *Service) Login(ctx context.Context, login, password, previousToken string) (string, SessionView, error) {
	var (
		id         int64
		name, hash string
		active     bool
		stage      string
	)
	err := s.db.QueryRow(ctx,
		`SELECT id, name, password_hash, active, activation_state FROM accounts WHERE login=$1`, login).
		Scan(&id, &name, &hash, &active, &stage)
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

	activation := ActivationState(stage)
	token, expiresAt, err := s.issue(ctx, id, hash, activation, previousToken)
	if err != nil {
		return "", SessionView{}, err
	}
	if activation != ActivationActive {
		// 受限会话不携带身份与课程，避免任何调用方误用。
		return token, SessionView{Activation: activation, ExpiresAt: expiresAt}, nil
	}
	view := SessionView{AccountID: id, Login: login, Name: name, Activation: activation, ExpiresAt: expiresAt}
	if view.Courses, err = s.courses(ctx, id); err != nil {
		return "", SessionView{}, err
	}
	return token, view, nil
}

// Resolve 按令牌摘要恢复会话，并重新检查账号启用、撤销、到期与激活阶段。
func (s *Service) Resolve(ctx context.Context, token string) (SessionView, error) {
	if token == "" {
		return SessionView{}, ErrSessionInvalid
	}
	var (
		view       SessionView
		restricted bool
		stage      string
	)
	err := s.db.QueryRow(ctx, `SELECT s.account_id, a.login, a.name, s.restricted, a.activation_state, s.expires_at
        FROM sessions s JOIN accounts a ON a.id=s.account_id
        WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at > now() AND a.active`,
		digest(token)).Scan(&view.AccountID, &view.Login, &view.Name, &restricted, &stage, &view.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return SessionView{}, ErrSessionInvalid
	}
	if err != nil {
		return SessionView{}, err
	}
	view.Activation = ActivationState(stage)
	// 受限令牌不能扩大权限。激活完成后旧受限会话已被撤销，若仍存在则要求重新登录。
	if restricted || view.Restricted() {
		if view.Activation == ActivationActive {
			return SessionView{}, ErrSessionInvalid
		}
		return SessionView{Activation: view.Activation, ExpiresAt: view.ExpiresAt}, nil
	}
	if view.Courses, err = s.courses(ctx, view.AccountID); err != nil {
		return SessionView{}, err
	}
	return view, nil
}

// PasswordVerification 是日常改密必须提交的原邮箱验证码。
type PasswordVerification struct {
	ID   int64
	Code string
}

// ChangePassword 按激活阶段处理改密：
// must_change 只核验当前密码并转入 pending_email；active 还需消费原邮箱改密码；
// pending_email 禁止改密。
func (s *Service) ChangePassword(ctx context.Context, token, current, next string, verification *PasswordVerification) (string, SessionView, error) {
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

	// 锁后取时并复核会话，避免锁等待期间过期或撤销的会话继续生效。
	session, err := s.lockSession(ctx, tx, token)
	if err != nil {
		return "", SessionView{}, err
	}
	if session.Activation == ActivationPendingEmail {
		return "", SessionView{}, ErrSessionRestricted
	}
	if bcrypt.CompareHashAndPassword([]byte(session.PasswordHash), []byte(current)) != nil {
		return "", SessionView{}, ErrPasswordMismatch
	}
	if bcrypt.CompareHashAndPassword([]byte(session.PasswordHash), []byte(next)) == nil {
		return "", SessionView{}, ErrPasswordReused
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	if err != nil {
		return "", SessionView{}, err
	}

	nextStage := ActivationActive
	if session.Activation == ActivationMustChange {
		nextStage = ActivationPendingEmail
		// 存量账号可能已有已验证邮箱：首次改密后直接进入 active，避免退回待绑。
		var verified bool
		if err := tx.QueryRow(ctx, "SELECT email_verified_at IS NOT NULL FROM accounts WHERE id=$1",
			session.AccountID).Scan(&verified); err != nil {
			return "", SessionView{}, err
		}
		if verified {
			nextStage = ActivationActive
		}
	} else if err := s.consumePasswordCode(ctx, tx, session, verification); err != nil {
		return "", SessionView{}, err
	}

	// must_change 列仅作为旧字段兼容保留，激活阶段以 activation_state 为准。
	if _, err := tx.Exec(ctx,
		"UPDATE accounts SET password_hash=$2, must_change=false, activation_state=$3 WHERE id=$1",
		session.AccountID, string(newHash), nextStage); err != nil {
		return "", SessionView{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE email_verifications SET invalidated_at=$2
        WHERE account_id=$1 AND consumed_at IS NULL AND invalidated_at IS NULL`,
		session.AccountID, session.Now); err != nil {
		return "", SessionView{}, err
	}
	// 撤销全部旧会话，含当前受限会话与同账号其他设备。
	if _, err := tx.Exec(ctx, "UPDATE sessions SET revoked_at=$2 WHERE account_id=$1 AND revoked_at IS NULL",
		session.AccountID, session.Now); err != nil {
		return "", SessionView{}, err
	}
	raw, newToken, expiresAt, err := s.newToken(session.Now)
	if err != nil {
		return "", SessionView{}, err
	}
	if _, err := tx.Exec(ctx,
		"INSERT INTO sessions(token_hash, account_id, restricted, expires_at) VALUES ($1,$2,$3,$4)",
		raw, session.AccountID, nextStage != ActivationActive, expiresAt); err != nil {
		return "", SessionView{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", SessionView{}, err
	}

	if nextStage != ActivationActive {
		return newToken, SessionView{Activation: nextStage, ExpiresAt: expiresAt}, nil
	}
	view := SessionView{AccountID: session.AccountID, Activation: ActivationActive, ExpiresAt: expiresAt}
	if err := s.db.QueryRow(ctx, "SELECT login, name FROM accounts WHERE id=$1", session.AccountID).
		Scan(&view.Login, &view.Name); err != nil {
		return "", SessionView{}, err
	}
	if view.Courses, err = s.courses(ctx, session.AccountID); err != nil {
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

// sessionAccount 是锁定账号后复核过的会话事实。
type sessionAccount struct {
	AccountID    int64
	PasswordHash string
	Activation   ActivationState
	Now          time.Time
}

// lockSession 先锁账号行，再读取服务端时钟并复核会话状态与到期时间。
func (s *Service) lockSession(ctx context.Context, tx pgx.Tx, token string) (sessionAccount, error) {
	var (
		out       sessionAccount
		stage     string
		expiresAt time.Time
		revokedAt pgtype.Timestamptz
		active    bool
	)
	err := tx.QueryRow(ctx, `SELECT a.id, a.password_hash, a.activation_state, s.expires_at, s.revoked_at, a.active
        FROM sessions s JOIN accounts a ON a.id=s.account_id
        WHERE s.token_hash=$1
        FOR UPDATE OF a`, digest(token)).
		Scan(&out.AccountID, &out.PasswordHash, &stage, &expiresAt, &revokedAt, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return sessionAccount{}, ErrSessionInvalid
	}
	if err != nil {
		return sessionAccount{}, err
	}
	out.Activation = ActivationState(stage)
	out.Now = s.now()
	if revokedAt.Valid || !active || !out.Now.Before(expiresAt) {
		return sessionAccount{}, ErrSessionInvalid
	}
	return out, nil
}

// consumePasswordCode 校验并消费 active 阶段的改密验证码；错码计次单独提交。
func (s *Service) consumePasswordCode(ctx context.Context, tx pgx.Tx, session sessionAccount, verification *PasswordVerification) error {
	if verification == nil || verification.ID <= 0 || len(verification.Code) != verificationCodeLength ||
		strings.Trim(verification.Code, "0123456789") != "" {
		return ErrCodeMismatch
	}
	row, err := s.lockVerification(ctx, tx, verification.ID, session.AccountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrVerificationNotFound
	}
	if err != nil {
		return err
	}
	if row.Purpose != PurposeChangePassword {
		return ErrVerificationUnavailable
	}
	if row.ConsumedAt.Valid {
		return ErrVerificationUnavailable
	}
	if row.Attempts >= s.policy.MaxAttempts {
		return ErrTooFrequent
	}
	if row.InvalidatedAt.Valid || !row.AcceptedAt.Valid {
		return ErrVerificationUnavailable
	}
	// 拿到验证码行锁后再取服务端时间，避免等待行锁期间越过到期点仍被受理。
	now := s.now()
	if !now.Before(row.ExpiresAt) {
		if err := s.invalidateGroupTx(ctx, tx, row.GroupID, now); err != nil {
			return err
		}
		return ErrVerificationUnavailable
	}
	if subtle.ConstantTimeCompare(row.CodeHash, digest(verification.Code)) != 1 {
		return s.countMismatch(ctx, tx, row, now)
	}
	if _, err := tx.Exec(ctx, "UPDATE email_verifications SET consumed_at=$2 WHERE id=$1", row.ID, now); err != nil {
		return err
	}
	return nil
}

// issue 在事务内轮换旧会话并写入新会话。
func (s *Service) issue(ctx context.Context, accountID int64, passwordHash string, activation ActivationState, previousToken string) (string, time.Time, error) {
	now := s.now()
	raw, token, expiresAt, err := s.newToken(now)
	if err != nil {
		return "", time.Time{}, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", time.Time{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	// A password reset after the initial bcrypt check must not leave a fresh
	// session backed by the old password. Serialize issuance with account updates.
	var currentHash, stage string
	var active bool
	err = tx.QueryRow(ctx, `SELECT password_hash, activation_state, active FROM accounts
        WHERE id=$1 FOR UPDATE`, accountID).Scan(&currentHash, &stage, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, ErrInvalidCredentials
	}
	if err != nil {
		return "", time.Time{}, err
	}
	if !active || currentHash != passwordHash || ActivationState(stage) != activation {
		return "", time.Time{}, ErrInvalidCredentials
	}
	if previousToken != "" {
		if _, err := tx.Exec(ctx,
			"UPDATE sessions SET revoked_at=$2 WHERE token_hash=$1 AND revoked_at IS NULL",
			digest(previousToken), now); err != nil {
			return "", time.Time{}, err
		}
	}
	if _, err := tx.Exec(ctx, "INSERT INTO sessions(token_hash, account_id, restricted, expires_at) VALUES ($1,$2,$3,$4)",
		raw, accountID, activation != ActivationActive, expiresAt); err != nil {
		return "", time.Time{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", time.Time{}, err
	}
	return token, expiresAt, nil
}

// newToken 返回入库的令牌摘要、下发给浏览器的明文令牌和到期时间。
func (s *Service) newToken(now time.Time) (sum []byte, token string, expiresAt time.Time, err error) {
	secret := make([]byte, 32)
	if _, err = rand.Read(secret); err != nil {
		return nil, "", time.Time{}, err
	}
	token = base64.RawURLEncoding.EncodeToString(secret)
	return digest(token), token, now.Add(SessionTTL), nil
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
