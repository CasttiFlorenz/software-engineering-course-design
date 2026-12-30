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

// EmailPurpose 是客户端申请验证码时的操作意图。
type EmailPurpose string

const (
	EmailActivate       EmailPurpose = "activate"
	EmailChangePassword EmailPurpose = "change_password"
	EmailChangeEmail    EmailPurpose = "change_email"
)

// VerificationPurpose 是验证码在库中的用途，换绑同组两条分别投递。
type VerificationPurpose string

const (
	PurposeActivate       VerificationPurpose = "activate"
	PurposeChangePassword VerificationPurpose = "change_password"
	PurposeChangeOld      VerificationPurpose = "change_old"
	PurposeChangeNew      VerificationPurpose = "change_new"
	PurposeRecover        VerificationPurpose = "recover"
)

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
	if view.Restricted() {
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

// RequestEmailVerification 核验会话阶段与当前密码，按账号限频后作废同用途旧组并投递验证码。
// 换绑在同一组内分别向原地址与新地址发码，返回新地址记录编号。
func (s *Service) RequestEmailVerification(ctx context.Context, token string, purpose EmailPurpose, currentPassword, targetEmail string) (PendingVerification, error) {
	targetEmail = strings.TrimSpace(targetEmail)
	switch purpose {
	case EmailActivate, EmailChangeEmail:
		if !validEmail(targetEmail) {
			return PendingVerification{}, ErrEmailInvalid
		}
	case EmailChangePassword:
		if targetEmail != "" {
			return PendingVerification{}, ErrEmailInvalid
		}
	default:
		return PendingVerification{}, ErrActivationStage
	}
	if currentPassword == "" {
		return PendingVerification{}, ErrPasswordMismatch
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return PendingVerification{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	session, err := s.lockSession(ctx, tx, token)
	if err != nil {
		return PendingVerification{}, err
	}
	now := session.Now
	switch purpose {
	case EmailActivate:
		if session.Activation == ActivationMustChange {
			return PendingVerification{}, ErrSessionRestricted
		}
		if session.Activation != ActivationPendingEmail {
			return PendingVerification{}, ErrActivationStage
		}
	case EmailChangePassword, EmailChangeEmail:
		if session.Activation != ActivationActive {
			return PendingVerification{}, ErrSessionRestricted
		}
	}
	if bcrypt.CompareHashAndPassword([]byte(session.PasswordHash), []byte(currentPassword)) != nil {
		return PendingVerification{}, ErrPasswordMismatch
	}

	var registered pgtype.Text
	if err := tx.QueryRow(ctx, "SELECT email FROM accounts WHERE id=$1", session.AccountID).
		Scan(&registered); err != nil {
		return PendingVerification{}, err
	}
	type delivery struct {
		purpose VerificationPurpose
		target  string
	}
	var deliveries []delivery
	switch purpose {
	case EmailActivate:
		deliveries = []delivery{{PurposeActivate, targetEmail}}
	case EmailChangePassword:
		if !registered.Valid {
			return PendingVerification{}, ErrActivationStage
		}
		deliveries = []delivery{{PurposeChangePassword, registered.String}}
	case EmailChangeEmail:
		if !registered.Valid {
			return PendingVerification{}, ErrActivationStage
		}
		if strings.EqualFold(registered.String, targetEmail) {
			return PendingVerification{}, ErrEmailMismatch
		}
		deliveries = []delivery{{PurposeChangeOld, registered.String}, {PurposeChangeNew, targetEmail}}
	}
	purposes := make([]string, 0, len(deliveries))
	for _, item := range deliveries {
		purposes = append(purposes, string(item.purpose))
	}

	// 按账号限制发送频率：间隔内的重复请求不产生新请求，也不覆盖旧请求。
	// 已失效的请求（含投递失败）不计入间隔，避免邮件故障把用户锁在限频窗口内。
	var recent int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM email_verifications
         WHERE account_id=$1 AND created_at > $2 AND invalidated_at IS NULL`,
		session.AccountID, now.Add(-s.policy.Interval)).Scan(&recent); err != nil {
		return PendingVerification{}, err
	}
	if recent > 0 {
		return PendingVerification{}, ErrTooFrequent
	}
	if s.mail == nil {
		// 无投递能力时不落库，避免留下无法确认的请求。
		return PendingVerification{}, ErrMailUnavailable
	}

	// 新请求只替代相同操作的旧组，其他用途的在途请求保持有效。
	if _, err := tx.Exec(ctx, `UPDATE email_verifications SET invalidated_at=$2
         WHERE account_id=$1 AND consumed_at IS NULL AND invalidated_at IS NULL AND purpose = ANY($3)`,
		session.AccountID, now, purposes); err != nil {
		return PendingVerification{}, err
	}

	group, err := verificationGroup()
	if err != nil {
		return PendingVerification{}, err
	}
	expiresAt := now.Add(s.policy.TTL)
	type issued struct {
		id      int64
		target  string
		code    string
		purpose VerificationPurpose
	}
	rows := make([]issued, 0, len(deliveries))
	for _, item := range deliveries {
		code, err := verificationCode()
		if err != nil {
			return PendingVerification{}, err
		}
		var id int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO email_verifications(account_id, group_id, purpose, target_email, code_hash, created_at, expires_at)
             VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
			session.AccountID, group, item.purpose, item.target, digest(code), now, expiresAt).Scan(&id); err != nil {
			return PendingVerification{}, err
		}
		rows = append(rows, issued{id: id, target: item.target, code: code, purpose: item.purpose})
	}
	if err := tx.Commit(ctx); err != nil {
		return PendingVerification{}, err
	}

	// 事务提交后才投递；任一封失败则整组失效，原邮箱不变。
	for _, row := range rows {
		if err := s.mail.SendVerification(ctx, fmt.Sprintf("email-verification/%d", row.id), row.target, row.code, expiresAt); err != nil {
			s.invalidateGroup(context.Background(), group)
			return PendingVerification{}, ErrMailUnavailable
		}
	}
	// 仅当整组仍为最新且有效时记录受理时间；迟到回执不能复活旧请求。
	tag, err := s.db.Exec(ctx, `UPDATE email_verifications SET accepted_at=$2
         WHERE group_id=$1 AND accepted_at IS NULL AND consumed_at IS NULL
           AND invalidated_at IS NULL AND expires_at > $2`, group, s.now())
	if err != nil {
		return PendingVerification{}, err
	}
	if int(tag.RowsAffected()) != len(rows) {
		s.invalidateGroup(context.Background(), group)
		return PendingVerification{}, ErrVerificationUnavailable
	}
	last := rows[len(rows)-1]
	if last.purpose != PurposeChangeNew {
		for _, row := range rows {
			if row.purpose == PurposeChangeNew {
				last = row
			}
		}
	}
	return PendingVerification{ID: last.id, ExpiresAt: expiresAt}, nil
}

// ConfirmEmailVerification 校验本组验证码，成功后在同一事务内消费本组、更新邮箱、
// 使其余验证码与旧会话失效并签发新的普通会话。
func (s *Service) ConfirmEmailVerification(ctx context.Context, token string, id int64, targetEmail, code, oldCode string) (ProfileView, string, time.Time, error) {
	targetEmail = strings.TrimSpace(targetEmail)
	code = strings.TrimSpace(code)
	oldCode = strings.TrimSpace(oldCode)
	if !validEmail(targetEmail) {
		return ProfileView{}, "", time.Time{}, ErrEmailInvalid
	}
	if len(code) != verificationCodeLength || strings.Trim(code, "0123456789") != "" {
		return ProfileView{}, "", time.Time{}, ErrCodeMismatch
	}
	if oldCode != "" && (len(oldCode) != verificationCodeLength || strings.Trim(oldCode, "0123456789") != "") {
		return ProfileView{}, "", time.Time{}, ErrCodeMismatch
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return ProfileView{}, "", time.Time{}, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	session, err := s.lockSession(ctx, tx, token)
	if err != nil {
		return ProfileView{}, "", time.Time{}, err
	}
	row, err := s.lockVerification(ctx, tx, id, session.AccountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProfileView{}, "", time.Time{}, ErrVerificationNotFound
	}
	if err != nil {
		return ProfileView{}, "", time.Time{}, err
	}
	// 客户端只持有新地址记录编号；提交同组原地址编号时按组定位新地址记录。
	if row.Purpose == PurposeChangeOld {
		row, err = s.lockGroupPurpose(ctx, tx, row.GroupID, PurposeChangeNew)
		if errors.Is(err, pgx.ErrNoRows) {
			return ProfileView{}, "", time.Time{}, ErrVerificationUnavailable
		}
		if err != nil {
			return ProfileView{}, "", time.Time{}, err
		}
	}
	if row.Purpose != PurposeActivate && row.Purpose != PurposeChangeNew {
		return ProfileView{}, "", time.Time{}, ErrVerificationUnavailable
	}
	expected := ActivationPendingEmail
	if row.Purpose == PurposeChangeNew {
		expected = ActivationActive
	}
	if row.ConsumedAt.Valid {
		return ProfileView{}, "", time.Time{}, ErrVerificationUnavailable
	}
	// 错码次数耗尽的请求按频率类错误提示，便于客户端引导重新申请。
	if row.Attempts >= s.policy.MaxAttempts {
		return ProfileView{}, "", time.Time{}, ErrTooFrequent
	}
	if row.InvalidatedAt.Valid || !row.AcceptedAt.Valid {
		return ProfileView{}, "", time.Time{}, ErrVerificationUnavailable
	}
	if row.TargetEmail != targetEmail {
		return ProfileView{}, "", time.Time{}, ErrEmailMismatch
	}
	if session.Activation != expected {
		return ProfileView{}, "", time.Time{}, ErrActivationStage
	}

	var oldRow *verificationRow
	if row.Purpose == PurposeChangeNew {
		// 换绑必须同时提供原地址与新地址验证码，任一不通过都不改动绑定。
		if oldCode == "" {
			if err := s.countMismatch(ctx, tx, row, s.now()); err != nil {
				return ProfileView{}, "", time.Time{}, err
			}
			return ProfileView{}, "", time.Time{}, ErrCodeMismatch
		}
		old, err := s.lockGroupPurpose(ctx, tx, row.GroupID, PurposeChangeOld)
		if errors.Is(err, pgx.ErrNoRows) {
			return ProfileView{}, "", time.Time{}, ErrVerificationUnavailable
		}
		if err != nil {
			return ProfileView{}, "", time.Time{}, err
		}
		if old.ConsumedAt.Valid || old.InvalidatedAt.Valid || !old.AcceptedAt.Valid {
			return ProfileView{}, "", time.Time{}, ErrVerificationUnavailable
		}
		oldRow = &old
	}
	// 相关验证记录全部加锁后再取服务端时间，避免等待行锁期间越过到期点仍被受理。
	now := s.now()
	if !now.Before(row.ExpiresAt) || (oldRow != nil && !now.Before(oldRow.ExpiresAt)) {
		// 恰好到期同样拒绝，并提交失效记录以免继续尝试。
		if err := s.invalidateGroupTx(ctx, tx, row.GroupID, now); err != nil {
			return ProfileView{}, "", time.Time{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ProfileView{}, "", time.Time{}, err
		}
		return ProfileView{}, "", time.Time{}, ErrVerificationUnavailable
	}
	if subtle.ConstantTimeCompare(row.CodeHash, digest(code)) != 1 {
		if err := s.countMismatch(ctx, tx, row, now); err != nil {
			return ProfileView{}, "", time.Time{}, err
		}
		return ProfileView{}, "", time.Time{}, ErrCodeMismatch
	}
	if oldRow != nil && subtle.ConstantTimeCompare(oldRow.CodeHash, digest(oldCode)) != 1 {
		if err := s.countMismatch(ctx, tx, row, now); err != nil {
			return ProfileView{}, "", time.Time{}, err
		}
		return ProfileView{}, "", time.Time{}, ErrCodeMismatch
	}

	// 消费、更新邮箱、作废其余验证码与旧会话必须同一事务提交，任一步失败都保留旧地址。
	if _, err := tx.Exec(ctx, `UPDATE email_verifications SET consumed_at=$2
        WHERE group_id=$1 AND consumed_at IS NULL AND invalidated_at IS NULL`, row.GroupID, now); err != nil {
		return ProfileView{}, "", time.Time{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE email_verifications SET invalidated_at=$2
        WHERE account_id=$1 AND consumed_at IS NULL AND invalidated_at IS NULL AND group_id<>$3`,
		session.AccountID, now, row.GroupID); err != nil {
		return ProfileView{}, "", time.Time{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE accounts SET email=$2, email_verified_at=$3,
        activation_state='active', must_change=false WHERE id=$1`,
		session.AccountID, targetEmail, now); err != nil {
		return ProfileView{}, "", time.Time{}, err
	}
	if _, err := tx.Exec(ctx, "UPDATE sessions SET revoked_at=$2 WHERE account_id=$1 AND revoked_at IS NULL",
		session.AccountID, now); err != nil {
		return ProfileView{}, "", time.Time{}, err
	}
	raw, newToken, expiresAt, err := s.newToken(now)
	if err != nil {
		return ProfileView{}, "", time.Time{}, err
	}
	if _, err := tx.Exec(ctx,
		"INSERT INTO sessions(token_hash, account_id, restricted, expires_at) VALUES ($1,$2,false,$3)",
		raw, session.AccountID, expiresAt); err != nil {
		return ProfileView{}, "", time.Time{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ProfileView{}, "", time.Time{}, err
	}

	view := SessionView{AccountID: session.AccountID, Activation: ActivationActive, ExpiresAt: expiresAt}
	if err := s.db.QueryRow(ctx, "SELECT login, name FROM accounts WHERE id=$1", session.AccountID).
		Scan(&view.Login, &view.Name); err != nil {
		return ProfileView{}, "", time.Time{}, err
	}
	if view.Courses, err = s.courses(ctx, session.AccountID); err != nil {
		return ProfileView{}, "", time.Time{}, err
	}
	profile, err := s.profileOf(ctx, s.db, view)
	if err != nil {
		return ProfileView{}, "", time.Time{}, err
	}
	return profile, newToken, expiresAt, nil
}

// verificationRow 是一条验证码记录在锁内的事实。
type verificationRow struct {
	ID            int64
	GroupID       string
	Purpose       VerificationPurpose
	TargetEmail   string
	CodeHash      []byte
	AcceptedAt    pgtype.Timestamptz
	ExpiresAt     time.Time
	Attempts      int
	ConsumedAt    pgtype.Timestamptz
	InvalidatedAt pgtype.Timestamptz
}

const verificationColumns = `id, group_id::text, purpose, target_email, code_hash, accepted_at,
    expires_at, failed_attempts, consumed_at, invalidated_at`

// lockVerification 按编号与账号锁一条记录，避免跨账号确认。
func (s *Service) lockVerification(ctx context.Context, tx pgx.Tx, id, accountID int64) (verificationRow, error) {
	var (
		row     verificationRow
		purpose string
	)
	err := tx.QueryRow(ctx, `SELECT `+verificationColumns+`
        FROM email_verifications WHERE id=$1 AND account_id=$2 FOR UPDATE`, id, accountID).
		Scan(&row.ID, &row.GroupID, &purpose, &row.TargetEmail, &row.CodeHash, &row.AcceptedAt,
			&row.ExpiresAt, &row.Attempts, &row.ConsumedAt, &row.InvalidatedAt)
	row.Purpose = VerificationPurpose(purpose)
	return row, err
}

// lockGroupPurpose 在同一组内按用途定位记录。
func (s *Service) lockGroupPurpose(ctx context.Context, tx pgx.Tx, group string, purpose VerificationPurpose) (verificationRow, error) {
	var (
		row     verificationRow
		scanned string
	)
	err := tx.QueryRow(ctx, `SELECT `+verificationColumns+`
        FROM email_verifications WHERE group_id=$1 AND purpose=$2 FOR UPDATE`, group, purpose).
		Scan(&row.ID, &row.GroupID, &scanned, &row.TargetEmail, &row.CodeHash, &row.AcceptedAt,
			&row.ExpiresAt, &row.Attempts, &row.ConsumedAt, &row.InvalidatedAt)
	row.Purpose = VerificationPurpose(scanned)
	return row, err
}

// countMismatch 提交错码计次；达到上限时整组失效。
func (s *Service) countMismatch(ctx context.Context, tx pgx.Tx, row verificationRow, now time.Time) error {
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
	return tx.Commit(ctx)
}

func (s *Service) invalidateGroupTx(ctx context.Context, tx pgx.Tx, group string, now time.Time) error {
	_, err := tx.Exec(ctx, `UPDATE email_verifications SET invalidated_at=$2
        WHERE group_id=$1 AND consumed_at IS NULL AND invalidated_at IS NULL`, group, now)
	return err
}

func (s *Service) invalidateGroup(ctx context.Context, group string) {
	_, _ = s.db.Exec(ctx, `UPDATE email_verifications SET invalidated_at=$2
        WHERE group_id=$1 AND consumed_at IS NULL AND invalidated_at IS NULL`, group, s.now())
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

// verificationGroup 生成组编号，供同组多条记录共用。
func verificationGroup() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
