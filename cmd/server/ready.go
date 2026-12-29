package main

import (
	"context"
	"errors"
	"os"

	"github.com/CasttiFlorenz/software-engineering-course-design/migrations"
	"github.com/jackc/pgx/v5"
)

func checkReady(ctx context.Context) error {
	if os.Getenv("PGDATABASE") == "" || os.Getenv("STORAGE_DIR") == "" {
		return errors.New("请配置 PGDATABASE 和 STORAGE_DIR")
	}
	conn, err := pgx.Connect(ctx, "")
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	if err := migrations.Verify(ctx, conn); err != nil {
		return err
	}
	return checkStorage(os.Getenv("STORAGE_DIR"))
}

func checkStorage(dir string) (err error) {
	// Never create a missing mount point or touch existing submissions.
	f, err := os.CreateTemp(dir, ".ready-*")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.Remove(f.Name())) }()
	_, writeErr := f.WriteString("ok")
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	data, err := os.ReadFile(f.Name())
	if err != nil {
		return err
	}
	if string(data) != "ok" {
		return errors.New("文件卷读写结果不一致")
	}
	return nil
}
