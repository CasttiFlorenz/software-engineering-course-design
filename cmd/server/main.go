package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/httpapi"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/identity"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	address := os.Getenv("HTTP_ADDR")
	if address == "" {
		address = "127.0.0.1:8080"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// 连接参数沿用 libpq 环境变量（PGDATABASE 等），与 cmd/db 保持一致。
	pool, err := pgxpool.New(ctx, "")
	if err != nil {
		return fmt.Errorf("数据库配置无效: %w", err)
	}
	defer pool.Close()

	server := &http.Server{
		Addr:              address,
		Handler:           httpapi.NewHandler(checkReady, identity.New(pool)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       time.Minute,
	}

	log.Printf("研改 API listening on %s", address)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
