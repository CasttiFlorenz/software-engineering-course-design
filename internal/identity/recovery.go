package identity

import (
	"context"
	"crypto/subtle"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/crypto/bcrypt"
)

// DefaultRecoveryInterval 是找回密码按来源与登录名限频的窗口。
const DefaultRecoveryInterval = time.Minute

// ErrRecoveryRejected 对账号不存在、未激活、无可用请求与错码统一返回，避免披露账号状态。
var ErrRecoveryRejected = errors.New("账号或验证码不正确")

// keyThrottle 是进程内的短期限频表，只保存来源与登录名的组合和时间，不写入磁盘。
type keyThrottle struct {
	mu       sync.Mutex
	interval time.Duration
	limit    int
	last     map[string]time.Time
}

func newKeyThrottle(interval time.Duration, limit int) *keyThrottle {
	return &keyThrottle{interval: interval, limit: limit, last: make(map[string]time.Time)}
}

func (t *keyThrottle) allow(key string, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if at, ok := t.last[key]; ok && now.Sub(at) < t.interval {
		return false
	}
	if len(t.last) >= t.limit {
		for item, at := range t.last {
			if now.Sub(at) >= t.interval {
				delete(t.last, item)
			}
		}
		// 清理后仍满则拒绝，避免内存被持续占用。
		if len(t.last) >= t.limit {
			return false
		}
	}
	t.last[key] = now
	return true
}

// RequestPasswordRecovery 只为启用且已激活的账号向已验证邮箱投递找回验证码。
// 任何不符合条件的情况都静默返回 nil，由调用方统一返回 202。
func (s *Service) RequestPasswordRecovery(ctx context.Context, source, login string) error {
	login = strings.TrimSpace(login)
	if login == "" {
		return nil
	}
	now := s.now()
	if !s.throttle.allow(source+"|"+login, now) {
		return nil
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var (
		accountID int64
		email     pgtype.Text
		stage     string
		active    bool
	)
	err = tx.QueryRow(ctx, `SELECT id, email, activation_state, active FROM accounts WHERE login=$1 FOR UPDATE`,
		login).Scan(&accountID, &email, &stage, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !active || stage != string(ActivationActive) || !email.Valid {
		return nil
	}
	// 账号维度限频，避免换来源绕过。
	var recent int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM email_verifications
         WHERE account_id=$1 AND purpose=$2 AND created_at > $3 AND invalidated_at IS NULL`,
		accountID, string(PurposeRecover), now.Add(-s.policy.Interval)).Scan(&recent); err != nil {
		return err
	}
	if recent > 0 {
		return nil
	}
	if s.mail == nil {
		return nil
	}

	if _, err := tx.Exec(ctx,
		`UPDATE email_verifications SET invalidated_at=$2
         WHERE account_id=$1 AND purpose=$3 AND consumed_at IS NULL AND invalidated_at IS NULL`,
		accountID, now, string(PurposeRecover)); err != nil {
		return err
	}
	group, err := verificationGroup()
	if err != nil {
		return err
	}
	code, err := verificationCode()
	if err != nil {
		return err
	}
	expiresAt := now.Add(s.policy.TTL)
	var id int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO email_verifications(account_id, group_id, purpose, target_email, code_hash, created_at, expires_at)
         VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
		accountID, group, string(PurposeRecover), email.String, digest(code), now, expiresAt).Scan(&id); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// 投递结果不改变公开响应；失败时作废本次请求，旧请求已失效。
	if err := s.mail.SendVerification(ctx, "password-recovery/"+group, email.String, code, expiresAt); err != nil {
		s.invalidateGroup(context.Background(), group)
		return nil
	}
	_, _ = s.db.Exec(ctx, `UPDATE email_verifications SET accepted_at=$2
        WHERE group_id=$1 AND accepted_at IS NULL AND consumed_at IS NULL
          AND invalidated_at IS NULL AND expires_at > $2`, group, s.now())
	return nil
}

// ConfirmPasswordRecovery 按登录名核销最新找回请求并重设密码，成功后必须重新登录。
// 所有失败统一返回 ErrRecoveryRejected，不披露账号或邮箱状态。
func (s *Service) ConfirmPasswordRecovery(ctx context.Context, login, code, newPassword string) error {
	login = strings.TrimSpace(login)
	code = strings.TrimSpace(code)
	if err := CheckPassword(newPassword); err != nil {
		return err
	}
	if login == "" || len(code) != verificationCodeLength || strings.Trim(code, "0123456789") != "" {
		return ErrRecoveryRejected
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var accountID int64
	err = tx.QueryRow(ctx, `SELECT id FROM accounts
        WHERE login=$1 AND active AND activation_state='active' FOR UPDATE`, login).Scan(&accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRecoveryRejected
	}
	if err != nil {
		return err
	}

	var (
		row     verificationRow
		purpose string
	)
	err = tx.QueryRow(ctx, `SELECT `+verificationColumns+`
        FROM email_verifications WHERE account_id=$1 AND purpose=$2
        ORDER BY created_at DESC, id DESC LIMIT 1 FOR UPDATE`,
		accountID, string(PurposeRecover)).
		Scan(&row.ID, &row.GroupID, &purpose, &row.TargetEmail, &row.CodeHash, &row.AcceptedAt,
			&row.ExpiresAt, &row.Attempts, &row.ConsumedAt, &row.InvalidatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRecoveryRejected
	}
	if err != nil {
		return err
	}
	// 账号与验证码行都加锁后再取服务端时间，避免等待锁期间越过到期点仍被受理。
	now := s.now()
	if row.ConsumedAt.Valid || row.InvalidatedAt.Valid || !row.AcceptedAt.Valid ||
		row.Attempts >= s.policy.MaxAttempts {
		return ErrRecoveryRejected
	}
	if !now.Before(row.ExpiresAt) {
		if err := s.invalidateGroupTx(ctx, tx, row.GroupID, now); err != nil {
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		return ErrRecoveryRejected
	}
	if subtle.ConstantTimeCompare(row.CodeHash, digest(code)) != 1 {
		attempts := row.Attempts + 1
		if attempts >= s.policy.MaxAttempts {
			if err := s.invalidateGroupTx(ctx, tx, row.GroupID, now); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "UPDATE email_verifications SET failed_attempts=$2 WHERE id=$1",
			row.ID, attempts); err != nil {
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
		return ErrRecoveryRejected
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		"UPDATE accounts SET password_hash=$2, must_change=false WHERE id=$1",
		accountID, string(newHash)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE email_verifications SET consumed_at=$2
        WHERE group_id=$1 AND consumed_at IS NULL AND invalidated_at IS NULL`, row.GroupID, now); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE email_verifications SET invalidated_at=$2
        WHERE account_id=$1 AND consumed_at IS NULL AND invalidated_at IS NULL`, accountID, now); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "UPDATE sessions SET revoked_at=$2 WHERE account_id=$1 AND revoked_at IS NULL",
		accountID, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
