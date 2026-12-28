package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

//go:embed assignments.sql
var testAssignments string

type member struct {
	login, name, role, course string
}

var testRoster = []member{
	{"T", "教师 T", "teacher", "M1"},
	{"H", "助教 H", "ta", "M1"}, {"J", "助教 J", "ta", "M1"},
	{"A", "学生 A", "student", "M1"}, {"B", "学生 B", "student", "M1"},
	{"C", "学生 C", "student", "M1"}, {"D", "学生 D", "student", "M1"},
	{"E", "学生 E", "student", "M1"}, {"X", "学生 X", "student", "M1-X"},
}

func validateRoster(rows []member) error {
	seen := make(map[string]int)
	for i, row := range rows {
		login := strings.TrimSpace(row.login)
		if login == "" {
			return fmt.Errorf("第 %d 行缺少账号", i+1)
		}
		if first, ok := seen[login]; ok {
			return fmt.Errorf("第 %d 行与第 %d 行账号重复", i+1, first)
		}
		if login != row.login {
			return fmt.Errorf("第 %d 行账号首尾有空白", i+1)
		}
		if strings.TrimSpace(row.name) == "" {
			return fmt.Errorf("第 %d 行缺少姓名", i+1)
		}
		seen[login] = i + 1
	}
	return nil
}

func insertRoster(ctx context.Context, tx pgx.Tx, rows []member, passwordVar func(string) string) error {
	if err := validateRoster(rows); err != nil {
		return err
	}
	used := make(map[string]bool)
	for _, row := range rows {
		key := passwordVar(row.login)
		password := os.Getenv(key)
		if strings.TrimSpace(password) == "" || len(password) > 72 {
			return fmt.Errorf("%s 不能为空或超过 bcrypt 的 72 字节上限", key)
		}
		if used[password] {
			return errors.New("请为每个测试账号设置独立的临时密码")
		}
		used[password] = true
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `WITH new_account AS (
            INSERT INTO accounts (login, name, password_hash) VALUES ($1, $2, $3) RETURNING id
        )
        INSERT INTO course_members (course_id, account_id, role, can_manage_assignments)
        VALUES ((SELECT id FROM courses WHERE code=$4), (SELECT id FROM new_account), $5, $6)`,
			row.login, row.name, string(hash), row.course, row.role, row.role == "teacher")
		if err != nil {
			return err
		}
	}
	return nil
}

// Only initialize a blank database. Replaying a completed initialization never
// updates an account, reactivates a membership or restores a revoked grant.
func initialized(ctx context.Context, tx pgx.Tx, login, name, code string) (bool, error) {
	var used, match bool
	err := tx.QueryRow(ctx, `SELECT
        EXISTS (SELECT FROM accounts) OR EXISTS (SELECT FROM courses),
        EXISTS (SELECT FROM course_members m
            JOIN accounts a ON a.id=m.account_id JOIN courses c ON c.id=m.course_id
            WHERE a.login=$1 AND a.name=$2 AND c.code=$3 AND m.role='teacher')`, login, name, code).Scan(&used, &match)
	if err != nil {
		return false, err
	}
	if used && !match {
		return false, errors.New("目标库已有其他数据，拒绝混入或覆盖")
	}
	return match, nil
}

func initTeacher(ctx context.Context, tx pgx.Tx) error {
	login := os.Getenv("YANGAI_TEACHER_LOGIN")
	teacher := strings.TrimSpace(os.Getenv("YANGAI_TEACHER_NAME"))
	code := strings.TrimSpace(os.Getenv("YANGAI_COURSE_CODE"))
	name := strings.TrimSpace(os.Getenv("YANGAI_COURSE_NAME"))
	if login == "" || teacher == "" || code == "" || name == "" {
		return errors.New("请配置 YANGAI_TEACHER_LOGIN、YANGAI_TEACHER_NAME、YANGAI_COURSE_CODE 和 YANGAI_COURSE_NAME")
	}
	if done, err := initialized(ctx, tx, login, teacher, code); done || err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "INSERT INTO courses (code, name) VALUES ($1, $2)", code, name); err != nil {
		return err
	}
	return insertRoster(ctx, tx, []member{{login, teacher, "teacher", code}},
		func(string) string { return "YANGAI_TEACHER_PASSWORD" })
}

func seedTest(ctx context.Context, tx pgx.Tx) error {
	done, err := initialized(ctx, tx, "T", "教师 T", "M1")
	if err != nil {
		return err
	}
	if done {
		// Validate the fixture identity without relying on mutable titles or permissions.
		var count int
		err := tx.QueryRow(ctx, `SELECT count(*) FROM accounts a
            JOIN course_members m ON m.account_id=a.id JOIN courses c ON c.id=m.course_id
            WHERE (c.code='M1' AND a.login IN ('T','H','J','A','B','C','D','E'))
               OR (c.code='M1-X' AND a.login='X')`).Scan(&count)
		if err != nil {
			return err
		}
		if count != len(testRoster) {
			return errors.New("测试名单不完整，拒绝覆盖已有数据")
		}
		return nil
	}
	if _, err := tx.Exec(ctx, "INSERT INTO courses(code, name) VALUES ('M1','测试班'), ('M1-X','外班')"); err != nil {
		return err
	}
	if err = insertRoster(ctx, tx, testRoster, func(login string) string {
		return "YANGAI_TEST_PASSWORD_" + login
	}); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, testAssignments)
	return err
}
