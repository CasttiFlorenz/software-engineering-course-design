package main

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Create a fresh database per scenario. Never migrate or reset the connection database.
func newDatabase(t *testing.T, admin *pgx.Conn, suffix string) *pgx.Conn {
	t.Helper()
	cfg := admin.Config()
	cfg.Database = "m1_" + strings.ToLower(rand.Text()) + suffix
	name := pgx.Identifier{cfg.Database}.Sanitize()
	_, err := admin.Exec(t.Context(), "CREATE DATABASE "+name)
	must(t, err)
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+name); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	db, err := pgx.ConnectConfig(t.Context(), cfg)
	must(t, err)
	t.Cleanup(func() { db.Close(context.Background()) })
	return db
}

func check(t *testing.T, db *pgx.Conn, query string) {
	t.Helper()
	var ok bool
	must(t, db.QueryRow(t.Context(), query).Scan(&ok))
	if !ok {
		t.Fatal(query)
	}
}

func reject(t *testing.T, db *pgx.Conn, state, query string) {
	t.Helper()
	_, err := db.Exec(t.Context(), query)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != state {
		t.Fatalf("expected SQLSTATE %s, got %v for %s", state, err, query)
	}
	t.Logf("rejected: %s %s", state, pgErr.ConstraintName)
}

func TestPostgres(t *testing.T) {
	if os.Getenv("YANGAI_DB_INTEGRATION") != "1" {
		t.Skip("set YANGAI_DB_INTEGRATION=1 to run on a standalone PostgreSQL test cluster")
	}
	if !strings.HasSuffix(os.Getenv("PGDATABASE"), "_test") {
		t.Fatal("PGDATABASE must end with _test")
	}
	admin, err := pgx.Connect(t.Context(), "")
	must(t, err)
	t.Cleanup(func() { admin.Close(context.Background()) })
	t.Run("migration-atomicity", func(t *testing.T) {
		db := newDatabase(t, admin, "_test")
		ctx := t.Context()
		// A conflict in 000003 must roll back 000001, 000002 and the ledger too.
		_, err := db.Exec(ctx, "CREATE TABLE stored_files (existing_data int)")
		must(t, err)
		var pgErr *pgconn.PgError
		if err = execute(ctx, db, "migrate"); !errors.As(err, &pgErr) || pgErr.Code != "42P07" {
			t.Fatalf("expected a table conflict, got %v", err)
		}
		check(t, db, `SELECT to_regclass('stored_files') IS NOT NULL AND to_regclass('accounts') IS NULL
			AND to_regclass('assignments') IS NULL AND to_regclass('schema_migrations') IS NULL`)
		_, err = db.Exec(ctx, "DROP TABLE stored_files")
		must(t, err)
		must(t, execute(ctx, db, "migrate"))
		_, err = db.Exec(ctx, "UPDATE schema_migrations SET checksum='changed' WHERE version='000002'")
		must(t, err)
		if err := execute(ctx, db, "migrate"); err == nil || !strings.Contains(err.Error(), "000002") {
			t.Fatal("changed migration was not detected")
		}
	})
	t.Run("teacher", func(t *testing.T) {
		db := newDatabase(t, admin, "_init")
		ctx := t.Context()
		t.Setenv("PGDATABASE", db.Config().Database)
		t.Setenv("YANGAI_TEACHER_LOGIN", "001")
		t.Setenv("YANGAI_TEACHER_NAME", "测试教师")
		t.Setenv("YANGAI_COURSE_CODE", "course")
		t.Setenv("YANGAI_COURSE_NAME", "Course")
		t.Setenv("YANGAI_TEACHER_PASSWORD", "")
		must(t, run(ctx, "migrate"))
		if run(ctx, "init") == nil {
			t.Fatal("missing password accepted")
		}
		check(t, db, "SELECT NOT EXISTS (SELECT FROM courses)")
		password := rand.Text()
		t.Setenv("YANGAI_TEACHER_PASSWORD", password)
		must(t, run(ctx, "init"))
		t.Setenv("YANGAI_TEACHER_PASSWORD", rand.Text())
		must(t, run(ctx, "init"))
		if run(ctx, "seed-test") == nil {
			t.Fatal("test seed accepted in a non-test database")
		}
		t.Setenv("YANGAI_TEACHER_NAME", "其他人")
		if run(ctx, "init") == nil {
			t.Fatal("identity conflict accepted")
		}
		t.Setenv("YANGAI_TEACHER_NAME", "测试教师")
		t.Setenv("YANGAI_TEACHER_LOGIN", "002")
		if run(ctx, "init") == nil {
			t.Fatal("second teacher accepted")
		}
		check(t, db, `SELECT (SELECT count(*) FROM accounts)=1 AND (SELECT count(*) FROM courses)=1
            AND NOT EXISTS (SELECT FROM assignments)
            AND (SELECT name='测试教师' AND active AND must_change AND email IS NULL FROM accounts)
            AND (SELECT role='teacher' AND active AND can_manage_assignments FROM course_members)`)
		var hash string
		must(t, db.QueryRow(ctx, "SELECT password_hash FROM accounts WHERE login='001'").Scan(&hash))
		must(t, bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)))
	})
	t.Run("submission-lifecycle", func(t *testing.T) { testSubmissionAPI(t, newDatabase(t, admin, "_test")) })
	t.Run("assignment-versions", func(t *testing.T) {
		testAssignmentsAPI(t, newDatabase(t, admin, "_test"))
	})
	t.Run("qa-grant-management", func(t *testing.T) {
		testGrantManagement(t, newDatabase(t, admin, "_test"))
	})
	t.Run("fixtures", func(t *testing.T) {
		ctx := t.Context()
		db := newDatabase(t, admin, "_test")
		for range 2 {
			must(t, execute(ctx, db, "migrate"))
		}
		check(t, db, `SELECT array_agg(version ORDER BY version)=ARRAY['000001','000002','000003','000004','000005'] FROM schema_migrations`)
		for _, row := range testRoster {
			t.Setenv("YANGAI_TEST_PASSWORD_"+row.login, rand.Text())
		}
		t.Setenv("YANGAI_TEST_PASSWORD_H", "")
		if execute(ctx, db, "seed-test") == nil {
			t.Fatal("incomplete import succeeded")
		}
		check(t, db, "SELECT NOT EXISTS (SELECT FROM accounts) AND NOT EXISTS (SELECT FROM courses)")
		t.Setenv("YANGAI_TEST_PASSWORD_H", os.Getenv("YANGAI_TEST_PASSWORD_T"))
		if err := execute(ctx, db, "seed-test"); err == nil || !strings.Contains(err.Error(), "独立") {
			t.Fatal("shared password accepted")
		}
		check(t, db, "SELECT NOT EXISTS (SELECT FROM accounts) AND NOT EXISTS (SELECT FROM courses)")
		t.Setenv("YANGAI_TEST_PASSWORD_H", rand.Text())
		for range 2 {
			must(t, execute(ctx, db, "seed-test"))
		}
		check(t, db, `SELECT (SELECT count(*) FROM accounts)=9 AND (SELECT count(*) FROM course_members)=9
            AND (SELECT count(*) FROM assignments)=2 AND (SELECT count(*) FROM requirement_formats)=2
            AND (SELECT count(*) FROM evaluation_criteria)=2 AND (SELECT count(*) FROM assignment_qa_staff)=3`)
		check(t, db, `SELECT bool_and(active AND must_change AND activation_state='must_change'
            AND name<>'' AND email IS NULL AND email_verified_at IS NULL) FROM accounts`)
		t.Run("identity", func(t *testing.T) { testIdentity(t, db) })
		check(t, db, `SELECT bool_and(m.active AND (m.can_manage_assignments=(a.login='T'))
            AND m.role=CASE a.login WHEN 'T' THEN 'teacher' WHEN 'J' THEN 'ta' WHEN 'H' THEN 'ta' ELSE 'student' END
            AND c.code=CASE a.login WHEN 'X' THEN 'M1-X' ELSE 'M1' END)
            FROM course_members m JOIN accounts a ON m.account_id=a.id JOIN courses c ON m.course_id=c.id`)
		check(t, db, `SELECT array_agg(a.login ORDER BY a.login)=ARRAY['H','T','T']
            AND bool_and(a.login<>'H' OR r.title='作业甲')
            FROM assignment_qa_staff s JOIN course_members m ON m.id=s.member_id
            JOIN accounts a ON a.id=m.account_id JOIN assignment_requirement_versions r ON r.assignment_id=s.assignment_id`)
		// Re-import must not reset changed credentials, disabled memberships or revoked permissions.
		hash, err := bcrypt.GenerateFromPassword([]byte(rand.Text()), bcrypt.MinCost)
		must(t, err)
		_, err = db.Exec(ctx, `UPDATE accounts SET password_hash=$1, must_change=false, activation_state='active',
            email='a@example.invalid', email_verified_at=now() WHERE login='A'`, string(hash))
		must(t, err)
		_, err = db.Exec(ctx, `DELETE FROM assignment_qa_staff WHERE member_id IN (SELECT id FROM course_members WHERE role='ta');
            UPDATE course_members SET active=false WHERE role='ta'`)
		must(t, err)
		must(t, execute(ctx, db, "seed-test"))
		var same bool
		must(t, db.QueryRow(ctx, `SELECT password_hash=$1 AND NOT must_change AND activation_state='active'
            AND email='a@example.invalid' AND email_verified_at IS NOT NULL FROM accounts WHERE login='A'`, string(hash)).Scan(&same))
		if !same {
			t.Fatal("password reset on re-import")
		}
		check(t, db, `SELECT (SELECT count(*) FROM assignment_qa_staff)=2
            AND (SELECT count(*) FROM course_members WHERE NOT active AND role='ta')=2`)
		t.Run("qa", func(t *testing.T) { testQA(t, db) })
		t.Run("references-and-restore", func(t *testing.T) {
			testReferences(t, db)
			testMembershipHistory(t, db)
			testRestore(t, admin, db)
		})
		t.Run("rollback", func(t *testing.T) { testRollback(t, db) })
	})
}

func testRestore(t *testing.T, admin, db *pgx.Conn) {
	t.Helper()
	restored := newDatabase(t, admin, "_test")
	dump := filepath.Join(t.TempDir(), "m1.dump")
	for _, cmd := range []*exec.Cmd{
		exec.CommandContext(t.Context(), "pg_dump", "-Fc", "-f", dump, db.Config().Database),
		exec.CommandContext(t.Context(), "pg_restore", "--exit-on-error", "--single-transaction", "--no-owner", "-d", restored.Config().Database, dump),
	} {
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	const query = `SELECT r.id,w.id,w.version_no,f.digest,s.author_member_id,m.account_id,v.id FROM submission_receipts r
        JOIN work_versions w ON w.id=r.work_version_id
        JOIN submission_records s ON s.sealed_version_id=w.id AND s.current_version_id=w.id
        JOIN course_members m ON m.id=s.author_member_id
        JOIN accounts u ON u.id=m.account_id AND u.login='A'
        JOIN stored_files f ON f.storage_key=w.storage_key
        JOIN assignment_requirement_versions v ON v.id=w.requirement_version_id
        JOIN assignments a ON a.id=w.assignment_id
        JOIN assignment_requirement_versions cur ON cur.id=a.current_requirement_version_id
        WHERE v.version_no=1 AND cur.version_no=2`
	type receipt struct {
		number, work                 int64
		version                      int
		digest                       string
		member, account, requirement int64
	}
	lookup := func(c *pgx.Conn) receipt {
		var r receipt
		must(t, c.QueryRow(t.Context(), query).Scan(&r.number, &r.work, &r.version, &r.digest,
			&r.member, &r.account, &r.requirement))
		return r
	}
	before, after := lookup(db), lookup(restored)
	if before != after || after.version != 1 || after.digest != "fixture-digest" {
		t.Fatal("receipt/version mismatch after pg_restore")
	}
	t.Logf("pg_restore: receipt %d -> work %d V%d still references requirement V1 after correction", after.number, after.work, after.version)
	must(t, execute(t.Context(), restored, "migrate"))
}

func testRollback(t *testing.T, db *pgx.Conn) {
	t.Helper()
	files, err := filepath.Glob("../../migrations/*.down.sql")
	must(t, err)
	if len(files) != 5 {
		t.Fatalf("expected five rollback scripts, found %d", len(files))
	}
	for i := len(files) - 1; i >= 0; i-- {
		sql, err := os.ReadFile(files[i])
		must(t, err)
		// Roll back the DDL and the corresponding ledger entry as one unit.
		err = pgx.BeginFunc(t.Context(), db, func(tx pgx.Tx) error {
			if _, err := tx.Exec(t.Context(), string(sql)); err != nil {
				return err
			}
			version, _, _ := strings.Cut(filepath.Base(files[i]), "_")
			_, err := tx.Exec(t.Context(), "DELETE FROM schema_migrations WHERE version=$1", version)
			return err
		})
		must(t, err)
	}
	check(t, db, "SELECT NOT EXISTS (SELECT FROM pg_tables WHERE schemaname='public' AND tablename<>'schema_migrations')")
	check(t, db, "SELECT NOT EXISTS (SELECT FROM schema_migrations)")
	must(t, execute(t.Context(), db, "migrate"))
	check(t, db, "SELECT count(*)=5 AND to_regclass('submission_receipts') IS NOT NULL AND to_regclass('assignment_qa_grant_audit') IS NOT NULL FROM schema_migrations")
}

// TestActivationRollback 覆盖带在途双码与找回码时的 000004 升级、回退与再升级：
// 回退必须先使旧结构无法表达的在途验证失效，再恢复旧唯一索引，且不复活旧码。
func TestActivationRollback(t *testing.T) {
	if os.Getenv("YANGAI_DB_INTEGRATION") != "1" {
		t.Skip("set YANGAI_DB_INTEGRATION=1 to run on a standalone PostgreSQL test cluster")
	}
	if !strings.HasSuffix(os.Getenv("PGDATABASE"), "_test") {
		t.Fatal("PGDATABASE must end with _test")
	}
	admin, err := pgx.Connect(t.Context(), "")
	must(t, err)
	t.Cleanup(func() { admin.Close(context.Background()) })

	db := newDatabase(t, admin, "_test")
	ctx := t.Context()
	must(t, execute(ctx, db, "migrate"))

	var accountID int64
	must(t, db.QueryRow(ctx, `INSERT INTO accounts(login,name,password_hash,must_change,activation_state,email,email_verified_at)
        VALUES('R1','回滚测试','x',false,'active','r1@example.invalid',now()) RETURNING id`).Scan(&accountID))
	// 在途换绑双码（同组）与找回码。
	_, err = db.Exec(ctx, `WITH g AS (SELECT gen_random_uuid() AS id),
        rows(purpose, target) AS (VALUES ('change_old','r1@example.invalid'), ('change_new','r2@example.invalid'))
        INSERT INTO email_verifications(account_id, group_id, purpose, target_email, code_hash, created_at, expires_at, accepted_at)
        SELECT $1, g.id, r.purpose, r.target, 'hash', now(), now()+interval '10 minutes', now() FROM g, rows r`,
		accountID)
	must(t, err)
	_, err = db.Exec(ctx, `INSERT INTO email_verifications(account_id, group_id, purpose, target_email, code_hash, created_at, expires_at, accepted_at)
        VALUES ($1, gen_random_uuid(), 'recover', 'r1@example.invalid', 'hash', now(), now()+interval '10 minutes', now())`,
		accountID)
	must(t, err)

	down, err := os.ReadFile("../../migrations/000004_activation_state.down.sql")
	must(t, err)
	// 模拟迁移工具：回退脚本与账本删除在同一事务提交。
	must(t, pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, string(down)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM schema_migrations WHERE version='000004'")
		return err
	}))
	// 在途验证全部失效，旧唯一索引按账号恢复。
	check(t, db, `SELECT NOT EXISTS (SELECT FROM email_verifications WHERE consumed_at IS NULL AND invalidated_at IS NULL)`)
	check(t, db, `SELECT count(*)=1 FROM pg_indexes WHERE schemaname='public'
        AND indexname='one_pending_verification' AND indexdef LIKE '%(account_id)%'`)
	check(t, db, `SELECT NOT EXISTS (SELECT FROM information_schema.columns
        WHERE table_name='email_verifications' AND column_name IN ('purpose','group_id'))`)

	// 再升级：只重放 000004，且旧码不会被重新启用。
	must(t, execute(ctx, db, "migrate"))
	check(t, db, `SELECT count(*)=5 FROM schema_migrations`)
	check(t, db, `SELECT count(*)=1 FROM pg_indexes WHERE schemaname='public'
        AND indexname='one_pending_verification' AND indexdef LIKE '%(account_id, purpose)%'`)
	check(t, db, `SELECT NOT EXISTS (SELECT FROM email_verifications WHERE consumed_at IS NULL AND invalidated_at IS NULL)`)

	// 升级后仍可正常申请同组双码。
	_, err = db.Exec(ctx, `WITH g AS (SELECT gen_random_uuid() AS id),
        rows(purpose, target) AS (VALUES ('change_old','r1@example.invalid'), ('change_new','r3@example.invalid'))
        INSERT INTO email_verifications(account_id, group_id, purpose, target_email, code_hash, created_at, expires_at)
        SELECT $1, g.id, r.purpose, r.target, 'hash', now(), now()+interval '10 minutes' FROM g, rows r`,
		accountID)
	must(t, err)
	check(t, db, `SELECT count(*)=2 FROM email_verifications v JOIN accounts a ON a.id=v.account_id
        WHERE a.login='R1' AND v.purpose IN ('change_old','change_new') AND v.invalidated_at IS NULL`)
}
