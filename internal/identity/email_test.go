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
}

func (f *fakeMailer) SendVerification(_ context.Context, _, to, code string, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, to)
	if f.codes == nil {
		f.codes = make(map[string]string)
	}
	f.codes[to] = code
	return nil
}

func (f *fakeMailer) codeFor(to string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.codes[to]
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
}

// TestEmailBindingFlow 覆盖 IT-13：正确码生效、错码与目标不符拒绝、重复确认与限频。
func TestEmailBindingFlow(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := t.Context()
	createMember(t, db, createCourse(t, db, "M1", "测试班"), "000201", "学生甲", "password-a", false)

	service := New(db)
	sender := &fakeMailer{}
	service.UseMailer(sender, MailPolicy{})

	token, _, err := service.Login(ctx, "000201", "password-a", "")
	if err != nil {
		t.Fatal(err)
	}
	profile, err := service.Profile(ctx, token)
	if err != nil || profile.Email != nil || len(profile.Courses) != 1 {
		t.Fatalf("unexpected initial profile: %+v %v", profile, err)
	}

	const target = "student@example.com"
	pending, err := service.RequestEmailVerification(ctx, token, "password-a", target)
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
	if _, err := service.ConfirmEmailVerification(ctx, token, pending.ID, "other@example.com", code); !errors.Is(err, ErrEmailMismatch) {
		t.Fatalf("mismatched target: %v", err)
	}
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	if _, err := service.ConfirmEmailVerification(ctx, token, pending.ID, target, wrong); !errors.Is(err, ErrCodeMismatch) {
		t.Fatalf("wrong code: %v", err)
	}
	if profile, err = service.Profile(ctx, token); err != nil || profile.Email != nil {
		t.Fatalf("失败后不应改动绑定: %+v %v", profile, err)
	}

	confirmed, err := service.ConfirmEmailVerification(ctx, token, pending.ID, target, code)
	if err != nil || confirmed.Email == nil || *confirmed.Email != target {
		t.Fatalf("confirm: %+v %v", confirmed, err)
	}
	// 验证码一次性消费。
	if _, err := service.ConfirmEmailVerification(ctx, token, pending.ID, target, code); !errors.Is(err, ErrVerificationUnavailable) {
		t.Fatalf("reused code: %v", err)
	}
	// 新请求在发送间隔内被拒绝，原邮箱保持不变。
	if _, err := service.RequestEmailVerification(ctx, token, "password-a", "next@example.com"); !errors.Is(err, ErrTooFrequent) {
		t.Fatalf("frequency limit: %v", err)
	}
	// 当前密码错误不得发码。
	if _, err := service.RequestEmailVerification(ctx, token, "wrong-password", "next@example.com"); !errors.Is(err, ErrPasswordMismatch) {
		t.Fatalf("wrong password: %v", err)
	}
	// 受限会话不能访问个人中心与邮箱接口。
	if _, err := service.Profile(ctx, ""); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("empty token: %v", err)
	}
}

// TestEmailSendFailureKeepsBinding 覆盖「模拟投递失败后重试」：失败不改绑定，旧地址仍有效。
func TestEmailSendFailureKeepsBinding(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := t.Context()
	createMember(t, db, createCourse(t, db, "M1", "测试班"), "000202", "学生乙", "password-b", false)

	service := New(db)
	sender := &fakeMailer{err: errors.New("resend down")}
	service.UseMailer(sender, MailPolicy{TTL: time.Minute})

	token, _, err := service.Login(ctx, "000202", "password-b", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.RequestEmailVerification(ctx, token, "password-b", "old@example.com"); !errors.Is(err, ErrMailUnavailable) {
		t.Fatalf("expected mail unavailable: %v", err)
	}
	profile, err := service.Profile(ctx, token)
	if err != nil || profile.Email != nil {
		t.Fatalf("失败后邮箱不应变化: %+v %v", profile, err)
	}

	// 失败请求不占发送间隔，恢复后可直接重试。
	sender.err = nil
	const target = "recovered@example.com"
	pending, err := service.RequestEmailVerification(ctx, token, "password-b", target)
	if err != nil {
		t.Fatal(err)
	}
	code := sender.codeFor(target)
	if _, err := service.ConfirmEmailVerification(ctx, token, pending.ID, target, code); err != nil {
		t.Fatal(err)
	}
	profile, err = service.Profile(ctx, token)
	if err != nil || profile.Email == nil || *profile.Email != target {
		t.Fatalf("重试后应生效: %+v %v", profile, err)
	}
}

// TestEmailExpiry 校验恰好到期也被拒绝，且不更新地址。
func TestEmailExpiry(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := t.Context()
	createMember(t, db, createCourse(t, db, "M1", "测试班"), "000203", "学生丙", "password-c", false)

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
	pending, err := service.RequestEmailVerification(ctx, token, "password-c", target)
	if err != nil {
		t.Fatal(err)
	}
	code := sender.codeFor(target)
	// 恰好到期即拒绝。
	clock = pending.ExpiresAt
	if _, err := service.ConfirmEmailVerification(ctx, token, pending.ID, target, code); !errors.Is(err, ErrVerificationUnavailable) {
		t.Fatalf("expired code accepted: %v", err)
	}
	profile, err := service.Profile(ctx, token)
	if err != nil || profile.Email != nil {
		t.Fatalf("过期后不应绑定: %+v %v", profile, err)
	}
}

// TestEmailAttemptLimit 达到错码上限后请求失效，需重新申请。
func TestEmailAttemptLimit(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := t.Context()
	createMember(t, db, createCourse(t, db, "M1", "测试班"), "000204", "学生丁", "password-d", false)

	service := New(db)
	sender := &fakeMailer{}
	service.UseMailer(sender, MailPolicy{MaxAttempts: 2, Interval: time.Nanosecond})

	token, _, err := service.Login(ctx, "000204", "password-d", "")
	if err != nil {
		t.Fatal(err)
	}
	const target = "limit@example.com"
	pending, err := service.RequestEmailVerification(ctx, token, "password-d", target)
	if err != nil {
		t.Fatal(err)
	}
	code := sender.codeFor(target)
	wrong := "000001"
	if code == wrong {
		wrong = "000002"
	}
	for i := range 2 {
		_, err := service.ConfirmEmailVerification(ctx, token, pending.ID, target, wrong)
		if !errors.Is(err, ErrCodeMismatch) {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	// 达到上限后即使输入正确码也不能生效。
	if _, err := service.ConfirmEmailVerification(ctx, token, pending.ID, target, code); !errors.Is(err, ErrTooFrequent) {
		t.Fatalf("limit not enforced: %v", err)
	}
	profile, err := service.Profile(ctx, token)
	if err != nil || profile.Email != nil {
		t.Fatalf("达到上限后不应绑定: %+v %v", profile, err)
	}
}

// TestEmailConcurrentConfirm 用两个独立连接同时确认，最多一次成功。
func TestEmailConcurrentConfirm(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := t.Context()
	createMember(t, db, createCourse(t, db, "M1", "测试班"), "000205", "学生戊", "password-e", false)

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
	pending, err := service.RequestEmailVerification(ctx, tokenA, "password-e", target)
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
			_, results[i] = service.ConfirmEmailVerification(ctx, token, pending.ID, target, code)
		}(i, item.service, item.token)
	}
	close(start)
	wg.Wait()

	success, failed := 0, 0
	for _, err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, ErrVerificationUnavailable):
			failed++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if success != 1 || failed != 1 {
		t.Fatalf("并发确认应恰好成功一次: %v", results)
	}
	profile, err := service.Profile(ctx, tokenA)
	if err != nil || profile.Email == nil || *profile.Email != target {
		t.Fatalf("最终应绑定一次: %+v %v", profile, err)
	}
}
