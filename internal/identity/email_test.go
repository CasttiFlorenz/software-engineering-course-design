package identity

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// fakeMailer 记录投递参数供断言，可注入失败模拟邮件服务不可用。
type fakeMailer struct {
	mu    sync.Mutex
	sent  []string
	codes map[string]string
	err   error
	// after 在记录本次投递后执行，用于模拟投递回执迟到期间产生了更新的请求。
	after func()
}

func (f *fakeMailer) SendVerification(_ context.Context, _, to, code string, _ time.Time) error {
	f.mu.Lock()
	if f.err != nil {
		err := f.err
		f.mu.Unlock()
		return err
	}
	f.sent = append(f.sent, to)
	if f.codes == nil {
		f.codes = make(map[string]string)
	}
	f.codes[to] = code
	hook := f.after
	f.after = nil
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	return nil
}

func (f *fakeMailer) codeFor(to string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.codes[to]
}

func (f *fakeMailer) setError(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

func TestValidEmailAndCode(t *testing.T) {
	valid := []string{"student@example.com", "a.b+c@sub.example.cn"}
	for _, address := range valid {
		if !validEmail(address) {
			t.Fatalf("%q rejected", address)
		}
	}
	invalid := []string{"", "no-at-sign", "a b@example.com", "@example.com", "a@", "Name <a@example.com>"}
	for _, address := range invalid {
		if validEmail(address) {
			t.Fatalf("%q accepted", address)
		}
	}
	for range 32 {
		code, err := verificationCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(code) != verificationCodeLength {
			t.Fatalf("unexpected code length: %q", code)
		}
		for _, r := range code {
			if r < '0' || r > '9' {
				t.Fatalf("code must be digits: %q", code)
			}
		}
	}
	groups := make(map[string]bool)
	for range 16 {
		group, err := verificationGroup()
		if err != nil {
			t.Fatal(err)
		}
		if len(group) != 36 || groups[group] {
			t.Fatalf("group must be unique uuid: %q", group)
		}
		groups[group] = true
	}
}

// TestActivationBindingFlow 覆盖 IT-13：待绑会话必须核验密码才能发码，
// 错码与目标不符拒绝，成功激活后签发普通会话且验证码一次性消费。
func TestActivationBindingFlow(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := t.Context()
	createMember(t, db, createCourse(t, db, "M1", "测试班"), "000201", "学生甲", "password-a", ActivationPendingEmail)

	service := New(db)
	sender := &fakeMailer{}
	service.UseMailer(sender, MailPolicy{})

	token, view, err := service.Login(ctx, "000201", "password-a", "")
	if err != nil {
		t.Fatal(err)
	}
	if view.Activation != ActivationPendingEmail {
		t.Fatalf("unexpected stage: %+v", view)
	}
	if _, err := service.Profile(ctx, token); !errors.Is(err, ErrSessionRestricted) {
		t.Fatalf("pending profile: %v", err)
	}

	const target = "student@example.com"
	if _, err := service.RequestEmailVerification(ctx, token, EmailActivate, "wrong-password", target); !errors.Is(err, ErrPasswordMismatch) {
		t.Fatalf("wrong password: %v", err)
	}
	pending, err := service.RequestEmailVerification(ctx, token, EmailActivate, "password-a", target)
	if err != nil {
		t.Fatal(err)
	}
	if pending.ID == 0 || !pending.ExpiresAt.After(time.Now()) {
		t.Fatalf("unexpected pending: %+v", pending)
	}
	code := sender.codeFor(target)
	if code == "" {
		t.Fatal("验证码未投递")
	}

	// 目标地址不符与错码都拒绝，且不影响后续正确确认。
	if _, _, _, err := service.ConfirmEmailVerification(ctx, token, pending.ID, "other@example.com", code, ""); !errors.Is(err, ErrEmailMismatch) {
		t.Fatalf("mismatched target: %v", err)
	}
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	if _, _, _, err := service.ConfirmEmailVerification(ctx, token, pending.ID, target, wrong, ""); !errors.Is(err, ErrCodeMismatch) {
		t.Fatalf("wrong code: %v", err)
	}
	if _, err := service.Profile(ctx, token); !errors.Is(err, ErrSessionRestricted) {
		t.Fatalf("失败后不应改动绑定: %v", err)
	}

	confirmed, activeToken, expiresAt, err := service.ConfirmEmailVerification(ctx, token, pending.ID, target, code, "")
	if err != nil || confirmed.Email == nil || *confirmed.Email != target {
		t.Fatalf("confirm: %+v %v", confirmed, err)
	}
	if expiresAt.IsZero() {
		t.Fatal("激活必须轮换会话")
	}
	active, err := service.Resolve(ctx, activeToken)
	if err != nil || active.Activation != ActivationActive || len(active.Courses) != 1 {
		t.Fatalf("active session: %+v %v", active, err)
	}
	if _, err := service.Resolve(ctx, token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("待绑会话在激活后仍有效: %v", err)
	}
	// 验证码一次性消费。
	if _, _, _, err := service.ConfirmEmailVerification(ctx, activeToken, pending.ID, target, code, ""); !errors.Is(err, ErrVerificationUnavailable) {
		t.Fatalf("reused code: %v", err)
	}
	// 新请求在发送间隔内被拒绝，原邮箱保持不变。
	if _, err := service.RequestEmailVerification(ctx, activeToken, EmailChangeEmail, "password-a", "next@example.com"); !errors.Is(err, ErrTooFrequent) {
		t.Fatalf("frequency limit: %v", err)
	}
	// 待绑会话不能申请改密或换绑验证码。
	if _, err := service.RequestEmailVerification(ctx, token, EmailChangePassword, "password-a", ""); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("revoked session accepted: %v", err)
	}
}

// TestEmailSendFailureKeepsBinding 覆盖「模拟投递失败后重试」：失败不改绑定，旧地址仍有效。
func TestEmailSendFailureKeepsBinding(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := t.Context()
	accountID := createMember(t, db, createCourse(t, db, "M1", "测试班"), "000202", "学生乙", "password-b", ActivationPendingEmail)

	service := New(db)
	sender := &fakeMailer{err: errors.New("resend down")}
	service.UseMailer(sender, MailPolicy{TTL: time.Minute, Interval: time.Nanosecond})

	token, _, err := service.Login(ctx, "000202", "password-b", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.RequestEmailVerification(ctx, token, EmailActivate, "password-b", "old@example.com"); !errors.Is(err, ErrMailUnavailable) {
		t.Fatalf("expected mail unavailable: %v", err)
	}
	var email *string
	if err := db.QueryRow(ctx, "SELECT email FROM accounts WHERE id=$1", accountID).Scan(&email); err != nil {
		t.Fatal(err)
	}
	if email != nil {
		t.Fatalf("失败后邮箱不应变化: %v", *email)
	}

	// 失败请求不占发送间隔，恢复后可直接重试。
	sender.setError(nil)
	const target = "recovered@example.com"
	pending, err := service.RequestEmailVerification(ctx, token, EmailActivate, "password-b", target)
	if err != nil {
		t.Fatal(err)
	}
	code := sender.codeFor(target)
	profile, _, _, err := service.ConfirmEmailVerification(ctx, token, pending.ID, target, code, "")
	if err != nil || profile.Email == nil || *profile.Email != target {
		t.Fatalf("重试后应生效: %+v %v", profile, err)
	}
}

// TestEmailExpiry 校验恰好到期也被拒绝，且不更新地址。
func TestEmailExpiry(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := t.Context()
	accountID := createMember(t, db, createCourse(t, db, "M1", "测试班"), "000203", "学生丙", "password-c", ActivationPendingEmail)

	clock := time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC)
	service := New(db)
	service.now = func() time.Time { return clock }
	sender := &fakeMailer{}
	service.UseMailer(sender, MailPolicy{TTL: 10 * time.Minute, Interval: time.Nanosecond, MaxAttempts: 3})

	token, _, err := service.Login(ctx, "000203", "password-c", "")
	if err != nil {
		t.Fatal(err)
	}
	const target = "late@example.com"
	pending, err := service.RequestEmailVerification(ctx, token, EmailActivate, "password-c", target)
	if err != nil {
		t.Fatal(err)
	}
	code := sender.codeFor(target)
	// 恰好到期即拒绝。
	clock = pending.ExpiresAt
	if _, _, _, err := service.ConfirmEmailVerification(ctx, token, pending.ID, target, code, ""); !errors.Is(err, ErrVerificationUnavailable) {
		t.Fatalf("expired code accepted: %v", err)
	}
	var email *string
	if err := db.QueryRow(ctx, "SELECT email FROM accounts WHERE id=$1", accountID).Scan(&email); err != nil {
		t.Fatal(err)
	}
	if email != nil {
		t.Fatalf("过期后不应绑定: %v", *email)
	}
}

// TestEmailAttemptLimit 达到错码上限后整组失效，需重新申请。
func TestEmailAttemptLimit(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := t.Context()
	createMember(t, db, createCourse(t, db, "M1", "测试班"), "000204", "学生丁", "password-d", ActivationPendingEmail)

	service := New(db)
	sender := &fakeMailer{}
	service.UseMailer(sender, MailPolicy{MaxAttempts: 2, Interval: time.Nanosecond})

	token, _, err := service.Login(ctx, "000204", "password-d", "")
	if err != nil {
		t.Fatal(err)
	}
	const target = "limit@example.com"
	pending, err := service.RequestEmailVerification(ctx, token, EmailActivate, "password-d", target)
	if err != nil {
		t.Fatal(err)
	}
	code := sender.codeFor(target)
	wrong := "000001"
	if code == wrong {
		wrong = "000002"
	}
	for i := range 2 {
		_, _, _, err := service.ConfirmEmailVerification(ctx, token, pending.ID, target, wrong, "")
		if !errors.Is(err, ErrCodeMismatch) {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	// 达到上限后即使输入正确码也不能生效。
	if _, _, _, err := service.ConfirmEmailVerification(ctx, token, pending.ID, target, code, ""); !errors.Is(err, ErrTooFrequent) {
		t.Fatalf("limit not enforced: %v", err)
	}
}

// TestEmailConcurrentConfirm 用两个独立连接同时确认，最多一次成功。
func TestEmailConcurrentConfirm(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := t.Context()
	accountID := createMember(t, db, createCourse(t, db, "M1", "测试班"), "000205", "学生戊", "password-e", ActivationPendingEmail)

	second, err := pgx.ConnectConfig(ctx, db.Config())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { second.Close(context.Background()) })

	service := New(db)
	other := New(second)
	sender := &fakeMailer{}
	service.UseMailer(sender, MailPolicy{Interval: time.Nanosecond})
	other.UseMailer(sender, MailPolicy{Interval: time.Nanosecond})

	tokenA, _, err := service.Login(ctx, "000205", "password-e", "")
	if err != nil {
		t.Fatal(err)
	}
	tokenB, _, err := other.Login(ctx, "000205", "password-e", "")
	if err != nil {
		t.Fatal(err)
	}
	const target = "race@example.com"
	pending, err := service.RequestEmailVerification(ctx, tokenA, EmailActivate, "password-e", target)
	if err != nil {
		t.Fatal(err)
	}
	code := sender.codeFor(target)

	results := make([]error, 2)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, item := range []struct {
		service *Service
		token   string
	}{{service, tokenA}, {other, tokenB}} {
		wg.Add(1)
		go func(i int, service *Service, token string) {
			defer wg.Done()
			<-start
			_, _, _, results[i] = service.ConfirmEmailVerification(ctx, token, pending.ID, target, code, "")
		}(i, item.service, item.token)
	}
	close(start)
	wg.Wait()

	success, failed := 0, 0
	for _, err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, ErrVerificationUnavailable), errors.Is(err, ErrSessionInvalid):
			failed++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if success != 1 || failed != 1 {
		t.Fatalf("并发确认应恰好成功一次: %v", results)
	}
	var verified bool
	if err := db.QueryRow(ctx, `SELECT email=$2 AND activation_state='active' FROM accounts WHERE id=$1`,
		accountID, target).Scan(&verified); err != nil {
		t.Fatal(err)
	}
	if !verified {
		t.Fatal("最终应绑定一次")
	}
}

// TestEmailChangeRequiresBothCodes 覆盖换绑：新址与原址各一封，两个验证码都正确才替换。
func TestEmailChangeRequiresBothCodes(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := t.Context()
	createMember(t, db, createCourse(t, db, "M1", "测试班"), "000206", "学生己", "password-f", ActivationActive)

	service := New(db)
	sender := &fakeMailer{}
	service.UseMailer(sender, MailPolicy{Interval: time.Nanosecond})

	token, view, err := service.Login(ctx, "000206", "password-f", "")
	if err != nil || view.Activation != ActivationActive {
		t.Fatalf("login: %+v %v", view, err)
	}
	const oldAddress = "000206@example.invalid"
	const target = "changed@example.com"
	pending, err := service.RequestEmailVerification(ctx, token, EmailChangeEmail, "password-f", target)
	if err != nil {
		t.Fatal(err)
	}
	newCode, oldCode := sender.codeFor(target), sender.codeFor(oldAddress)
	if newCode == "" || oldCode == "" {
		t.Fatal("换绑应分别向原地址与新地址发码")
	}

	// 缺少原地址码或原地址码错误时都不改动绑定。
	if _, _, _, err := service.ConfirmEmailVerification(ctx, token, pending.ID, target, newCode, ""); !errors.Is(err, ErrCodeMismatch) {
		t.Fatalf("missing old code: %v", err)
	}
	wrong := "000000"
	if oldCode == wrong {
		wrong = "111111"
	}
	if _, _, _, err := service.ConfirmEmailVerification(ctx, token, pending.ID, target, newCode, wrong); !errors.Is(err, ErrCodeMismatch) {
		t.Fatalf("wrong old code: %v", err)
	}
	profile, err := service.Profile(ctx, token)
	if err != nil || profile.Email == nil || *profile.Email != oldAddress {
		t.Fatalf("失败后不应改动绑定: %+v %v", profile, err)
	}
	// 目标地址必须与原地址不同。
	if _, err := service.RequestEmailVerification(ctx, token, EmailChangeEmail, "password-f", oldAddress); !errors.Is(err, ErrEmailMismatch) {
		t.Fatalf("same address accepted: %v", err)
	}

	confirmed, newToken, _, err := service.ConfirmEmailVerification(ctx, token, pending.ID, target, newCode, oldCode)
	if err != nil || confirmed.Email == nil || *confirmed.Email != target {
		t.Fatalf("change: %+v %v", confirmed, err)
	}
	active, err := service.Resolve(ctx, newToken)
	if err != nil || active.Activation != ActivationActive || len(active.Courses) != 1 {
		t.Fatalf("rotated session: %+v %v", active, err)
	}
	if _, err := service.Resolve(ctx, token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("换绑后旧会话仍有效: %v", err)
	}
	// 「换绑后退出重登只显示新邮箱」：重新登录读到新地址。
	if err := service.Logout(ctx, newToken); err != nil {
		t.Fatal(err)
	}
	relogin, _, err := service.Login(ctx, "000206", "password-f", "")
	if err != nil {
		t.Fatal(err)
	}
	next, err := service.Profile(ctx, relogin)
	if err != nil || next.Email == nil || *next.Email != target {
		t.Fatalf("relogin profile: %+v %v", next, err)
	}
}

// TestLateReceiptConflicts 覆盖投递回执迟到：请求在受理回执前已被新请求替代时返回 409。
func TestLateReceiptConflicts(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := t.Context()
	createMember(t, db, createCourse(t, db, "M1", "测试班"), "000207", "学生庚", "password-g", ActivationPendingEmail)

	service := New(db)
	sender := &fakeMailer{}
	service.UseMailer(sender, MailPolicy{Interval: time.Nanosecond})

	token, _, err := service.Login(ctx, "000207", "password-g", "")
	if err != nil {
		t.Fatal(err)
	}
	const target = "late@example.com"
	// 第一封邮件发出后、受理回执写入前，同一用途产生了更新的请求。
	sender.after = func() {
		other := New(db)
		other.UseMailer(&fakeMailer{}, MailPolicy{Interval: time.Nanosecond})
		if _, err := other.RequestEmailVerification(ctx, token, EmailActivate, "password-g", target); err != nil {
			t.Errorf("second request: %v", err)
		}
	}
	if _, err := service.RequestEmailVerification(ctx, token, EmailActivate, "password-g", target); !errors.Is(err, ErrVerificationUnavailable) {
		t.Fatalf("迟到的受理回执应返回冲突: %v", err)
	}
}
