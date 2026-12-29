package identity

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/crypto/bcrypt"
)

const (
	// 验证码有效期、发送间隔与尝试上限都是服务端正值配置，业务时间统一使用 UTC。
	DefaultVerificationTTL = 10 * time.Minute
	DefaultSendInterval    = time.Minute
	DefaultMaxAttempts     = 5
	verificationCodeLength = 6
	maxEmailBytes          = 254
)

var (
	ErrSessionRestricted       = errors.New("首次改密完成前不能使用该功能")
	ErrEmailInvalid            = errors.New("邮箱地址格式不正确")
	ErrVerificationNotFound    = errors.New("验证请求不存在")
	ErrVerificationUnavailable = errors.New("验证请求已失效，请重新发送")
	ErrEmailMismatch           = errors.New("目标邮箱与验证请求不一致")
	ErrCodeMismatch            = errors.New("验证码不正确")
	ErrTooFrequent             = errors.New("请求过于频繁，请稍后重试")
	ErrMailUnavailable         = errors.New("邮件服务暂不可用，请稍后重试")
)

// Mailer 由 internal/mail 的 Resend 适配器实现，测试替换为本地模拟实现。
// 验证码只出现在邮件正文中，不写入日志、响应或持久化明文。
type Mailer interface {
	SendVerification(ctx context.Context, key, to, code string, expiresAt time.Time) error
}

// MailPolicy 允许部署环境覆盖默认的验证码时效、发送间隔与尝试上限。
type MailPolicy struct {
	TTL         time.Duration
	Interval    time.Duration
	MaxAttempts int
}

// ProfileView 是个人中心对外暴露的白名单字段，姓名、学号或工号与课程只读。
type ProfileView struct {
	AccountID int64
	Login     string
	Name      string
	Courses   []CourseRole
	Email     *string
}

// PendingVerification 只在邮件服务受理后返回，原邮箱在确认前保持不变。
type PendingVerification struct {
	ID        int64
	ExpiresAt time.Time
}

// UseMailer 注入邮件适配器并覆盖策略；非正值保留默认配置。
func (s *Service) UseMailer(sender Mailer, policy MailPolicy) {
	s.mail = sender
	if policy.TTL > 0 {
		s.policy.TTL = policy.TTL
	}
	if policy.Interval > 0 {
		s.policy.Interval = policy.Interval
	}
	if policy.MaxAttempts > 0 {
		s.policy.MaxAttempts = policy.MaxAttempts
	}
}

// Profile 返回本人资料与已验证邮箱，受限会话一律拒绝。
func (s *Service) Profile(ctx context.Context, token string) (ProfileView, error) {
	view, err := s.Resolve(ctx, token)
	if err != nil {
		return ProfileView{}, err
	}
	if view.MustChange {
		return ProfileView{}, ErrSessionRestricted
	}
	return s.profileOf(ctx, s.db, view)
}

type queryer interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (s *Service) profileOf(ctx context.Context, q queryer, view SessionView) (ProfileView, error) {
	profile := ProfileView{AccountID: view.AccountID, Login: view.Login, Name: view.Name, Courses: view.Courses}
	// 只读已验证地址；未绑定或被教师重置清空时返回 null。
	var email pgtype.Text
	err := q.QueryRow(ctx, `SELECT email FROM accounts WHERE id=$1 AND email_verified_at IS NOT NULL`,
		view.AccountID).Scan(&email)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return ProfileView{}, err
	}
	if email.Valid {
		profile.Email = &email.String
	}
	return profile, nil
}

// RequestEmailVerification 核验普通会话与当前密码，按账号限频后作废旧请求并投递验证码。
// 邮件服务未获受理时请求作废，返回 ErrMailUnavailable，原邮箱保持不变。
func (s *Service) RequestEmailVerification(ctx context.Context, token, currentPassword, targetEmail string) (PendingVerification, error) {
	targetEmail = strings.TrimSpace(targetEmail)
	if !validEmail(targetEmail) {
		return PendingVerification{}, ErrEmailInvalid
	}
	view, err := s.Resolve(ctx, token)
	if err != nil {
		return PendingVerification{}, err
	}
	if view.MustChange {
		return PendingVerification{}, ErrSessionRestricted
	}
	if currentPassword == "" {
		return PendingVerification{}, ErrPasswordMismatch
	}

	now := s.now()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return PendingVerification{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var hash string
	err = tx.QueryRow(ctx, `SELECT a.password_hash FROM sessions s JOIN accounts a ON a.id=s.account_id
        WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at > $2 AND a.active
        FOR UPDATE OF a`, digest(token), now).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return PendingVerification{}, ErrSessionInvalid
	}
	if err != nil {
		return PendingVerification{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(currentPassword)) != nil {
		return PendingVerification{}, ErrPasswordMismatch
	}

	// 按账号限制发送频率：间隔内的重复请求不产生新请求，也不覆盖旧请求。
	// 已失效的请求（含投递失败）不计入间隔，避免邮件故障把用户锁在限频窗口内。
	var recent int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM email_verifications
         WHERE account_id=$1 AND created_at > $2 AND invalidated_at IS NULL`,
		view.AccountID, now.Add(-s.policy.Interval)).Scan(&recent); err != nil {
		return PendingVerification{}, err
	}
	if recent > 0 {
		return PendingVerification{}, ErrTooFrequent
	}
	if s.mail == nil {
		// 无投递能力时不落库，避免留下无法确认的请求。
		return PendingVerification{}, ErrMailUnavailable
	}

	if _, err := tx.Exec(ctx,
		`UPDATE email_verifications SET invalidated_at=$2
         WHERE account_id=$1 AND consumed_at IS NULL AND invalidated_at IS NULL`,
		view.AccountID, now); err != nil {
		return PendingVerification{}, err
	}
	code, err := verificationCode()
	if err != nil {
		return PendingVerification{}, err
	}
	expiresAt := now.Add(s.policy.TTL)
	var id int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO email_verifications(account_id, target_email, code_hash, created_at, expires_at)
         VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		view.AccountID, targetEmail, digest(code), now, expiresAt).Scan(&id); err != nil {
		return PendingVerification{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return PendingVerification{}, err
	}

	// 事务提交后才投递；失败立即作废本次请求，原邮箱不变。
	if err := s.mail.SendVerification(ctx, fmt.Sprintf("email-verification/%d", id), targetEmail, code, expiresAt); err != nil {
		_, _ = s.db.Exec(context.Background(),
			`UPDATE email_verifications SET invalidated_at=$2
             WHERE id=$1 AND accepted_at IS NULL AND consumed_at IS NULL`, id, s.now())
		return PendingVerification{}, ErrMailUnavailable
	}
	// 仅在请求仍最新、未失效、未过期时记录受理时间；迟到回执不能复活旧请求。
	tag, err := s.db.Exec(ctx,
		`UPDATE email_verifications SET accepted_at=$2
         WHERE id=$1 AND accepted_at IS NULL AND consumed_at IS NULL AND invalidated_at IS NULL AND expires_at > $2`,
		id, s.now())
	if err != nil {
		return PendingVerification{}, err
	}
	if tag.RowsAffected() == 0 {
		return PendingVerification{}, ErrVerificationUnavailable
	}
	return PendingVerification{ID: id, ExpiresAt: expiresAt}, nil
}

// ConfirmEmailVerification 校验本人最新已受理、目标一致且未过期的请求，错码计次，
// 成功后在同一事务内消费验证码并更新已验证邮箱。
func (s *Service) ConfirmEmailVerification(ctx context.Context, token string, id int64, targetEmail, code string) (ProfileView, error) {
	targetEmail = strings.TrimSpace(targetEmail)
	code = strings.TrimSpace(code)
	if !validEmail(targetEmail) {
		return ProfileView{}, ErrEmailInvalid
	}
	if len(code) != verificationCodeLength || strings.Trim(code, "0123456789") != "" {
		return ProfileView{}, ErrCodeMismatch
	}
	view, err := s.Resolve(ctx, token)
	if err != nil {
		return ProfileView{}, err
	}
	if view.MustChange {
		return ProfileView{}, ErrSessionRestricted
	}

	now := s.now()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return ProfileView{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var accountID int64
	err = tx.QueryRow(ctx, `SELECT a.id FROM sessions s JOIN accounts a ON a.id=s.account_id
        WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at > $2 AND a.active
        FOR UPDATE OF a`, digest(token), now).Scan(&accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProfileView{}, ErrSessionInvalid
	}
	if err != nil {
		return ProfileView{}, err
	}

	var (
		target                            string
		codeHash                          []byte
		expiresAt                         time.Time
		attempts                          int
		acceptedAt, consumedAt, invalidAt pgtype.Timestamptz
	)
	err = tx.QueryRow(ctx, `SELECT target_email, code_hash, accepted_at, expires_at, failed_attempts,
            consumed_at, invalidated_at FROM email_verifications WHERE id=$1 AND account_id=$2 FOR UPDATE`,
		id, accountID).Scan(&target, &codeHash, &acceptedAt, &expiresAt, &attempts, &consumedAt, &invalidAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProfileView{}, ErrVerificationNotFound
	}
	if err != nil {
		return ProfileView{}, err
	}
	if consumedAt.Valid {
		return ProfileView{}, ErrVerificationUnavailable
	}
	// 错码次数耗尽的请求按频率类错误提示，便于客户端引导重新申请。
	if attempts >= s.policy.MaxAttempts {
		return ProfileView{}, ErrTooFrequent
	}
	if invalidAt.Valid || !acceptedAt.Valid {
		return ProfileView{}, ErrVerificationUnavailable
	}
	if !now.Before(expiresAt) {
		// 恰好到期同样拒绝，并提交失效记录以免继续尝试。
		if _, err := tx.Exec(ctx, `UPDATE email_verifications SET invalidated_at=$2 WHERE id=$1`, id, now); err != nil {
			return ProfileView{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ProfileView{}, err
		}
		return ProfileView{}, ErrVerificationUnavailable
	}
	if target != targetEmail {
		return ProfileView{}, ErrEmailMismatch
	}
	if subtle.ConstantTimeCompare(codeHash, digest(code)) != 1 {
		// 错码计次必须提交，否则无法在下一次请求中累计到上限。
		attempts++
		var err error
		if attempts >= s.policy.MaxAttempts {
			_, err = tx.Exec(ctx,
				`UPDATE email_verifications SET failed_attempts=$2, invalidated_at=$3 WHERE id=$1`,
				id, attempts, now)
		} else {
			_, err = tx.Exec(ctx, `UPDATE email_verifications SET failed_attempts=$2 WHERE id=$1`, id, attempts)
		}
		if err != nil {
			return ProfileView{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ProfileView{}, err
		}
		return ProfileView{}, ErrCodeMismatch
	}

	// 消费验证码与更新地址必须同一事务提交，任一步失败都保留旧地址。
	if _, err := tx.Exec(ctx, `UPDATE email_verifications SET consumed_at=$2 WHERE id=$1`, id, now); err != nil {
		return ProfileView{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE accounts SET email=$2, email_verified_at=$3 WHERE id=$1`,
		accountID, targetEmail, now); err != nil {
		return ProfileView{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ProfileView{}, err
	}
	return ProfileView{AccountID: accountID, Login: view.Login, Name: view.Name, Courses: view.Courses, Email: &targetEmail}, nil
}

// validEmail 只接受可解析且与原文一致的地址，拒绝含空白的输入。
func validEmail(address string) bool {
	if address == "" || len(address) > maxEmailBytes || strings.ContainsAny(address, " \t\r\n") {
		return false
	}
	parsed, err := mail.ParseAddress(address)
	if err != nil || parsed.Address != address || !strings.Contains(address, "@") {
		return false
	}
	return true
}

// verificationCode 生成定长数字验证码，保留前导零。
func verificationCode() (string, error) {
	limit := new(big.Int).Exp(big.NewInt(10), big.NewInt(verificationCodeLength), nil)
	value, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%0*d", verificationCodeLength, value), nil
}
