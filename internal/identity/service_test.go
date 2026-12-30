package identity

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/CasttiFlorenz/software-engineering-course-design/migrations"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

func TestCheckPassword(t *testing.T) {
	valid := []string{"12345678", "复杂口令-with-ASCII", strings.Repeat("a", MaxPasswordBytes)}
	for _, password := range valid {
		if err := CheckPassword(password); err != nil {
			t.Fatalf("%q rejected: %v", password, err)
		}
	}
	invalid := []string{"", "short", strings.Repeat("a", MaxPasswordBytes+1), "        "}
	for _, password := range invalid {
		if !errors.Is(CheckPassword(password), ErrPasswordPolicy) {
			t.Fatalf("%q accepted", password)
		}
	}
}

func TestTokensAreOpaqueAndUnique(t *testing.T) {
	service := &Service{now: func() time.Time { return time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC) }}
	seen := make(map[string]bool)
	for range 32 {
		sum, token, expiresAt, err := service.newToken(service.now())
		if err != nil {
			t.Fatal(err)
		}
		if token == "" || seen[token] || string(sum) == token || len(sum) != 32 {
			t.Fatal("token must be unique and stored only as a digest")
		}
		if !expiresAt.Equal(time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC)) {
			t.Fatalf("unexpected expiry: %s", expiresAt)
		}
		seen[token] = true
	}
}

// TestServicePostgres 覆盖 IT-01/IT-12：临时密码登录、首次改密进入待绑、
// 绑定邮箱激活后进入课程，以及日常改密必须提交原邮箱验证码。
// 需要独立 PostgreSQL 测试库：YANGAI_DB_INTEGRATION=1 且 PGDATABASE 以 _test 结尾。
func TestServicePostgres(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := t.Context()
	const (
		login    = "000101"
		tempPass = "temp-password"
		newPass  = "next-password"
		daily    = "daily-password"
		target   = "000101@example.invalid"
	)
	hash, err := bcrypt.GenerateFromPassword([]byte(tempPass), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	courseID := createCourse(t, db, "M1", "测试班")
	var accountID int64
	if err := db.QueryRow(ctx,
		"INSERT INTO accounts(login, name, password_hash) VALUES ($1,'测试学生',$2) RETURNING id",
		login, string(hash)).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx,
		"INSERT INTO course_members(course_id, account_id, role) VALUES ($1,$2,'student')",
		courseID, accountID); err != nil {
		t.Fatal(err)
	}

	service := New(db)
	sender := &fakeMailer{}
	service.UseMailer(sender, MailPolicy{Interval: time.Nanosecond})

	// 错误凭据统一拒绝，不区分账号是否存在。
	if _, _, err := service.Login(ctx, login, "wrong-password", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, _, err := service.Login(ctx, "999999", "wrong-password", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown account: %v", err)
	}

	// 临时密码只签发 must_change 受限会话，且响应不含身份与课程。
	restrictedToken, restricted, err := service.Login(ctx, login, tempPass, "")
	if err != nil {
		t.Fatal(err)
	}
	if restricted.Activation != ActivationMustChange || restricted.Name != "" || len(restricted.Courses) != 0 {
		t.Fatalf("restricted view leaked fields: %+v", restricted)
	}
	view, err := service.Resolve(ctx, restrictedToken)
	if err != nil || view.Activation != ActivationMustChange {
		t.Fatalf("resolve restricted: %+v %v", view, err)
	}
	if _, err := service.Profile(ctx, restrictedToken); !errors.Is(err, ErrSessionRestricted) {
		t.Fatalf("restricted profile: %v", err)
	}

	// 改密失败不解除限制。
	if _, _, err := service.ChangePassword(ctx, restrictedToken, "wrong-password", newPass, nil); !errors.Is(err, ErrPasswordMismatch) {
		t.Fatalf("wrong current password: %v", err)
	}
	if _, _, err := service.ChangePassword(ctx, restrictedToken, tempPass, "short", nil); !errors.Is(err, ErrPasswordPolicy) {
		t.Fatalf("policy violation: %v", err)
	}
	if _, _, err := service.ChangePassword(ctx, restrictedToken, tempPass, tempPass, nil); !errors.Is(err, ErrPasswordReused) {
		t.Fatalf("reused password: %v", err)
	}
	if view, err := service.Resolve(ctx, restrictedToken); err != nil || view.Activation != ActivationMustChange {
		t.Fatalf("failed change must keep the restriction: %+v %v", view, err)
	}

	// 首次改密成功：签发待绑会话，旧会话与临时密码立即失效。
	pendingToken, pending, err := service.ChangePassword(ctx, restrictedToken, tempPass, newPass, nil)
	if err != nil {
		t.Fatal(err)
	}
	if pending.Activation != ActivationPendingEmail || pending.Name != "" || len(pending.Courses) != 0 {
		t.Fatalf("pending view leaked fields: %+v", pending)
	}
	if _, err := service.Resolve(ctx, restrictedToken); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("old session still valid: %v", err)
	}
	if _, _, err := service.Login(ctx, login, tempPass, ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("temporary password still valid: %v", err)
	}
	// 待绑阶段禁止改密，也不返回身份；重新登录仍停在本阶段。
	if _, _, err := service.ChangePassword(ctx, pendingToken, newPass, daily, nil); !errors.Is(err, ErrSessionRestricted) {
		t.Fatalf("pending change password: %v", err)
	}
	if _, err := service.Profile(ctx, pendingToken); !errors.Is(err, ErrSessionRestricted) {
		t.Fatalf("pending profile: %v", err)
	}
	pendingToken, pending, err = service.Login(ctx, login, newPass, pendingToken)
	if err != nil || pending.Activation != ActivationPendingEmail {
		t.Fatalf("relogin pending: %+v %v", pending, err)
	}

	// 申请激活码：错误当前密码拒绝，正确后投递。
	if _, err := service.RequestEmailVerification(ctx, pendingToken, EmailActivate, "wrong-password", target); !errors.Is(err, ErrPasswordMismatch) {
		t.Fatalf("activation with wrong password: %v", err)
	}
	activation, err := service.RequestEmailVerification(ctx, pendingToken, EmailActivate, newPass, target)
	if err != nil {
		t.Fatal(err)
	}
	code := sender.codeFor(target)
	if code == "" {
		t.Fatal("验证码未投递")
	}
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	if _, _, _, err := service.ConfirmEmailVerification(ctx, pendingToken, activation.ID, target, wrong, ""); !errors.Is(err, ErrCodeMismatch) {
		t.Fatalf("wrong code: %v", err)
	}
	profile, activeToken, _, err := service.ConfirmEmailVerification(ctx, pendingToken, activation.ID, target, code, "")
	if err != nil || profile.Email == nil || *profile.Email != target {
		t.Fatalf("activate: %+v %v", profile, err)
	}
	active, err := service.Resolve(ctx, activeToken)
	if err != nil || active.Activation != ActivationActive || len(active.Courses) != 1 {
		t.Fatalf("active view: %+v %v", active, err)
	}
	if _, err := service.Resolve(ctx, pendingToken); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("pending session still valid after activation: %v", err)
	}

	// 退出后重放旧凭证失败；重复退出仍成功。
	if err := service.Logout(ctx, activeToken); err != nil {
		t.Fatal(err)
	}
	if err := service.Logout(ctx, activeToken); err != nil {
		t.Fatalf("repeated logout: %v", err)
	}
	if _, err := service.Resolve(ctx, activeToken); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("logout did not revoke: %v", err)
	}

	// 新密码可登录，登录轮换旧 Cookie 会话。
	token2, view2, err := service.Login(ctx, login, newPass, "")
	if err != nil || view2.Activation != ActivationActive {
		t.Fatalf("login with new password: %+v %v", view2, err)
	}
	if _, _, err := service.Login(ctx, login, newPass, token2); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Resolve(ctx, token2); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("rotated session still valid: %v", err)
	}

	// 日常改密必须提交原邮箱验证码。
	token3, _, err := service.Login(ctx, login, newPass, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.ChangePassword(ctx, token3, newPass, daily, nil); !errors.Is(err, ErrCodeMismatch) {
		t.Fatalf("daily change without code: %v", err)
	}
	password, err := service.RequestEmailVerification(ctx, token3, EmailChangePassword, newPass, "")
	if err != nil {
		t.Fatal(err)
	}
	dailyToken, dailyView, err := service.ChangePassword(ctx, token3, newPass, daily,
		&PasswordVerification{ID: password.ID, Code: sender.codeFor(target)})
	if err != nil || dailyView.Activation != ActivationActive {
		t.Fatalf("daily change: %+v %v", dailyView, err)
	}
	if _, err := service.Resolve(ctx, token3); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("daily change did not revoke old session: %v", err)
	}

	// 停用账号后既有会话失效。
	if _, err := db.Exec(ctx, "UPDATE accounts SET active=false WHERE id=$1", accountID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Resolve(ctx, dailyToken); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("inactive account resolved: %v", err)
	}
}

// TestAccountSwitchIsolation 覆盖验收场景「退出与换号」的数据隔离。
func TestAccountSwitchIsolation(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := t.Context()
	service := New(db)

	courseA := createCourse(t, db, "M1-A", "甲班")
	courseB := createCourse(t, db, "M1-B", "乙班")
	createMember(t, db, courseA, "000101", "学生甲", "password-a", ActivationActive)
	createMember(t, db, courseB, "000102", "学生乙", "password-b", ActivationActive)

	tokenA, viewA, err := service.Login(ctx, "000101", "password-a", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(viewA.Courses) != 1 || viewA.Courses[0].CourseID != courseA {
		t.Fatalf("A 看到了不该看到的课程: %+v", viewA.Courses)
	}

	// 同一浏览器切换账号：B 登录时传入 A 的 Cookie，A 的会话被轮换撤销。
	tokenB, viewB, err := service.Login(ctx, "000102", "password-b", tokenA)
	if err != nil {
		t.Fatal(err)
	}
	if len(viewB.Courses) != 1 || viewB.Courses[0].CourseID != courseB || viewB.Name != "学生乙" {
		t.Fatalf("B 看到了 A 的数据: %+v", viewB)
	}
	if _, err := service.Resolve(ctx, tokenA); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("换号后 A 的旧会话仍有效: %v", err)
	}

	// A 重新登录后退出，B 的会话不受影响，A 的凭证不可重放。
	tokenA2, _, err := service.Login(ctx, "000101", "password-a", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Logout(ctx, tokenA2); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Resolve(ctx, tokenA2); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("退出后 A 的凭证仍有效: %v", err)
	}
	if view, err := service.Resolve(ctx, tokenB); err != nil || len(view.Courses) != 1 || view.Courses[0].CourseID != courseB {
		t.Fatalf("A 退出影响了 B 的会话: %+v %v", view, err)
	}
}

func newIntegrationDB(t *testing.T) *pgx.Conn {
	t.Helper()
	if os.Getenv("YANGAI_DB_INTEGRATION") != "1" {
		t.Skip("set YANGAI_DB_INTEGRATION=1 to run on a standalone PostgreSQL test cluster")
	}
	if !strings.HasSuffix(os.Getenv("PGDATABASE"), "_test") {
		t.Fatal("PGDATABASE must end with _test")
	}
	ctx := t.Context()
	admin, err := pgx.Connect(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close(context.Background()) })

	cfg := admin.Config()
	cfg.Database = "m1_" + strings.ToLower(rand.Text()) + "_test"
	name := pgx.Identifier{cfg.Database}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+name); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	db, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close(context.Background()) })
	if err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return migrations.Apply(ctx, tx) }); err != nil {
		t.Fatal(err)
	}
	return db
}

func createCourse(t *testing.T, db *pgx.Conn, code, name string) int64 {
	t.Helper()
	var id int64
	if err := db.QueryRow(t.Context(), "INSERT INTO courses(code, name) VALUES ($1,$2) RETURNING id", code, name).
		Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func createMember(t *testing.T, db *pgx.Conn, courseID int64, login, name, password string, stage ActivationState) int64 {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	var id int64
	switch stage {
	case ActivationActive:
		// 已激活账号必须有已验证邮箱。
		err = db.QueryRow(ctx,
			`INSERT INTO accounts(login, name, password_hash, must_change, activation_state, email, email_verified_at)
             VALUES ($1,$2,$3,false,'active',$4,now()) RETURNING id`,
			login, name, string(hash), login+"@example.invalid").Scan(&id)
	case ActivationPendingEmail:
		err = db.QueryRow(ctx,
			`INSERT INTO accounts(login, name, password_hash, must_change, activation_state)
             VALUES ($1,$2,$3,false,'pending_email') RETURNING id`,
			login, name, string(hash)).Scan(&id)
	default:
		err = db.QueryRow(ctx,
			"INSERT INTO accounts(login, name, password_hash) VALUES ($1,$2,$3) RETURNING id",
			login, name, string(hash)).Scan(&id)
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx,
		"INSERT INTO course_members(course_id, account_id, role) VALUES ($1,$2,'student')", courseID, id); err != nil {
		t.Fatal(err)
	}
	return id
}
