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
		sum, token, expiresAt, err := service.newToken()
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

// TestServicePostgres 覆盖 IT-01/IT-12 的账号切换与首次改密路径。
// 需要独立 PostgreSQL 测试库：YANGAI_DB_INTEGRATION=1 且 PGDATABASE 以 _test 结尾。
func TestServicePostgres(t *testing.T) {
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

	const (
		login    = "000101"
		tempPass = "temp-password"
		newPass  = "next-password"
	)
	hash, err := bcrypt.GenerateFromPassword([]byte(tempPass), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	var accountID, courseID int64
	if err := db.QueryRow(ctx, "INSERT INTO courses(code, name) VALUES ('M1','测试班') RETURNING id").
		Scan(&courseID); err != nil {
		t.Fatal(err)
	}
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

	// 错误凭据统一拒绝，不区分账号是否存在。
	if _, _, err := service.Login(ctx, login, "wrong-password", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, _, err := service.Login(ctx, "999999", "wrong-password", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown account: %v", err)
	}

	// 临时密码只签发受限会话，且响应不含身份与课程。
	restrictedToken, restricted, err := service.Login(ctx, login, tempPass, "")
	if err != nil {
		t.Fatal(err)
	}
	if !restricted.MustChange || restricted.Name != "" || len(restricted.Courses) != 0 {
		t.Fatalf("restricted view leaked fields: %+v", restricted)
	}
	view, err := service.Resolve(ctx, restrictedToken)
	if err != nil || !view.MustChange {
		t.Fatalf("resolve restricted: %+v %v", view, err)
	}

	// 改密失败不解除限制。
	if _, _, err := service.ChangePassword(ctx, restrictedToken, "wrong-password", newPass); !errors.Is(err, ErrPasswordMismatch) {
		t.Fatalf("wrong current password: %v", err)
	}
	if _, _, err := service.ChangePassword(ctx, restrictedToken, tempPass, "short"); !errors.Is(err, ErrPasswordPolicy) {
		t.Fatalf("policy violation: %v", err)
	}
	if _, _, err := service.ChangePassword(ctx, restrictedToken, tempPass, tempPass); !errors.Is(err, ErrPasswordReused) {
		t.Fatalf("reused password: %v", err)
	}
	if view, err := service.Resolve(ctx, restrictedToken); err != nil || !view.MustChange {
		t.Fatalf("failed change must keep the restriction: %+v %v", view, err)
	}

	// 改密成功：签发普通会话，旧会话不可重放。
	ordinaryToken, ordinary, err := service.ChangePassword(ctx, restrictedToken, tempPass, newPass)
	if err != nil {
		t.Fatal(err)
	}
	if ordinary.MustChange || ordinary.Login != login || len(ordinary.Courses) != 1 {
		t.Fatalf("ordinary view: %+v", ordinary)
	}
	if _, err := service.Resolve(ctx, restrictedToken); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("old session still valid: %v", err)
	}
	if _, _, err := service.Login(ctx, login, tempPass, ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("temporary password still valid: %v", err)
	}

	// 退出后重放旧凭证失败；重复退出仍成功。
	if err := service.Logout(ctx, ordinaryToken); err != nil {
		t.Fatal(err)
	}
	if err := service.Logout(ctx, ordinaryToken); err != nil {
		t.Fatalf("repeated logout: %v", err)
	}
	if _, err := service.Resolve(ctx, ordinaryToken); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("logout did not revoke: %v", err)
	}

	// 新密码可登录，且登录轮换旧 Cookie 会话。
	firstToken, first, err := service.Login(ctx, login, newPass, "")
	if err != nil || first.MustChange {
		t.Fatalf("login with new password: %+v %v", first, err)
	}
	if _, _, err := service.Login(ctx, login, newPass, firstToken); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Resolve(ctx, firstToken); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("rotated session still valid: %v", err)
	}

	// 停用账号后既有会话失效。
	if _, err := db.Exec(ctx, "UPDATE accounts SET active=false WHERE id=$1", accountID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Resolve(ctx, ordinaryToken); !errors.Is(err, ErrSessionInvalid) {
		t.Fatalf("inactive account resolved: %v", err)
	}
}
