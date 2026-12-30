package identity

import (
	"errors"
	"testing"
	"time"
)

// TestPasswordRecovery 覆盖 UC-29：统一受理、按来源限频、错码统一拒绝、
// 成功后撤销全部会话并须用新密码重新登录。
func TestPasswordRecovery(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := t.Context()
	courseID := createCourse(t, db, "M1", "测试班")
	createMember(t, db, courseID, "000301", "学生甲", "old-password", ActivationActive)
	inactive := createMember(t, db, courseID, "000302", "学生乙", "old-password", ActivationActive)
	if _, err := db.Exec(ctx, "UPDATE accounts SET active=false WHERE id=$1", inactive); err != nil {
		t.Fatal(err)
	}

	service := New(db)
	sender := &fakeMailer{}
	service.UseMailer(sender, MailPolicy{Interval: time.Nanosecond})

	// 不存在、停用与空登录名都不投递，也不返回错误。
	for _, login := range []string{"999999", "000302", ""} {
		if err := service.RequestPasswordRecovery(ctx, "203.0.113.1", login); err != nil {
			t.Fatalf("%q: %v", login, err)
		}
	}
	if len(sender.sent) != 0 {
		t.Fatalf("不应向不合条件的账号投递: %v", sender.sent)
	}

	if err := service.RequestPasswordRecovery(ctx, "203.0.113.1", "000301"); err != nil {
		t.Fatal(err)
	}
	const address = "000301@example.invalid"
	code := sender.codeFor(address)
	if code == "" {
		t.Fatal("找回验证码未投递")
	}
	// 同一来源与登录名在窗口内重复申请不再投递。
	if err := service.RequestPasswordRecovery(ctx, "203.0.113.1", "000301"); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 1 {
		t.Fatalf("限频失效: %v", sender.sent)
	}

	// 错码、规则不符与不存在账号都不披露原因。
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	if err := service.ConfirmPasswordRecovery(ctx, "000301", wrong, "recovered-password"); !errors.Is(err, ErrRecoveryRejected) {
		t.Fatalf("wrong code: %v", err)
	}
	if err := service.ConfirmPasswordRecovery(ctx, "000301", code, "short"); !errors.Is(err, ErrPasswordPolicy) {
		t.Fatalf("policy: %v", err)
	}
	if err := service.ConfirmPasswordRecovery(ctx, "999999", code, "recovered-password"); !errors.Is(err, ErrRecoveryRejected) {
		t.Fatalf("unknown account: %v", err)
	}

	token, _, err := service.Login(ctx, "000301", "old-password", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ConfirmPasswordRecovery(ctx, "000301", code, "recovered-password"); err != nil {
		t.Fatal(err)
	}
	// 找回成功后撤销全部会话，旧密码立即失效。
	if _, err := service.Resolve(ctx, token); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("找回后旧会话仍有效: %v", err)
	}
	if _, _, err := service.Login(ctx, "000301", "old-password", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("旧密码仍可登录: %v", err)
	}
	if _, view, err := service.Login(ctx, "000301", "recovered-password", ""); err != nil || view.Activation != ActivationActive {
		t.Fatalf("新密码登录: %+v %v", view, err)
	}
	// 同一验证码不能重复使用。
	if err := service.ConfirmPasswordRecovery(ctx, "000301", code, "another-password"); !errors.Is(err, ErrRecoveryRejected) {
		t.Fatalf("reused code: %v", err)
	}
}
