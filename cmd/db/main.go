// Command db applies M1 migrations and initializes an empty database.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/CasttiFlorenz/software-engineering-course-design/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func main() {
	if len(os.Args) != 2 || (os.Args[1] != "migrate" && os.Args[1] != "init" && os.Args[1] != "seed-test") {
		fmt.Fprintln(os.Stderr, "用法: db migrate | init | seed-test")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := run(ctx, os.Args[1]); err != nil {
		// Database error details can contain values from a failing row.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			fmt.Fprintf(os.Stderr, "数据库操作失败 (SQLSTATE %s, %s)\n", pgErr.Code, pgErr.ConstraintName)
		} else {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}
	fmt.Println(os.Args[1], "完成")
}

func run(ctx context.Context, action string) error {
	if os.Getenv("PGDATABASE") == "" {
		return errors.New("请先指定 PGDATABASE")
	}
	conn, err := pgx.Connect(ctx, "")
	if err != nil {
		return errors.New("数据库连接失败，请检查 PostgreSQL 服务和 PG 环境变量")
	}
	defer conn.Close(context.Background())
	return execute(ctx, conn, action)
}

func execute(ctx context.Context, conn *pgx.Conn, action string) error {
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if action == "migrate" {
			return migrations.Apply(ctx, tx)
		}
		var database string
		if err := tx.QueryRow(ctx, "SELECT current_database()").Scan(&database); err != nil {
			return err
		}
		if action == "seed-test" && !strings.HasSuffix(database, "_test") {
			return errors.New("仅允许在名称以 _test 结尾的独立数据库中导入虚构数据")
		}
		if _, err := tx.Exec(ctx, "LOCK TABLE accounts, courses IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return err
		}
		switch action {
		case "init":
			return initTeacher(ctx, tx)
		case "seed-test":
			return seedTest(ctx, tx)
		default:
			return errors.New("未知操作")
		}
	})
}
