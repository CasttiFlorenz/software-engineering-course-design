package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/access"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/assignment"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/httpapi"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/identity"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/mail"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/storage"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/submission"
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
	storageDir := os.Getenv("STORAGE_DIR")
	if storageDir == "" {
		return errors.New("请配置 STORAGE_DIR 私有文件目录")
	}
	// Validate an existing mount before opening it; do not silently substitute
	// another directory if the private volume is missing.
	if err := checkStorage(storageDir); err != nil {
		return fmt.Errorf("私有文件卷不可用: %w", err)
	}
	files, err := storage.New(storageDir)
	if err != nil {
		return fmt.Errorf("私有文件卷不可用: %w", err)
	}
	defer files.Close()
	maintenance, err := storage.MaintenanceFromEnv()
	if err != nil {
		return err
	}
	fileDB := storage.NewPostgres(pool)
	lifetime, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	maintenanceCtx, cancelMaintenance := context.WithCancel(lifetime)
	maintenanceDone := make(chan struct{})
	go func() {
		defer close(maintenanceDone)
		files.Maintain(maintenanceCtx, maintenance, fileDB, func(n int, err error) {
			if err != nil && maintenanceCtx.Err() == nil {
				log.Print("私有文件清理未完成，保留文件并稍后重试")
			}
			if n > 0 {
				log.Printf("私有文件清理：回收 %d 个孤立文件", n)
			}
		})
	}()
	defer func() { cancelMaintenance(); <-maintenanceDone }()

	submissions := submission.New(pool, files)
	// 先补偿停机期间到期的作品，随后独立于文件清理任务定时复核。
	scan := func() {
		scanCtx, cancelScan := context.WithTimeout(maintenanceCtx, 20*time.Second)
		defer cancelScan()
		n, err := submissions.SealDue(scanCtx)
		if err != nil && maintenanceCtx.Err() == nil {
			log.Print("到期作品封存未完成，下轮重试")
		}
		if n > 0 {
			log.Printf("封存完成：%d", n)
		}
	}
	scan()
	sealDone := make(chan struct{})
	go func() {
		defer close(sealDone)
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-maintenanceCtx.Done():
				return
			case <-ticker.C:
				scan()
			}
		}
	}()
	defer func() { cancelMaintenance(); <-sealDone }()

	accounts := identity.New(pool)
	// 邮件配置由运行环境注入；缺少密钥时不注册发送能力，接口返回 503 且不改动绑定。
	if apiKey := os.Getenv("RESEND_API_KEY"); apiKey != "" {
		accounts.UseMailer(mail.NewResend(apiKey, os.Getenv("RESEND_FROM"), os.Getenv("RESEND_BASE_URL")),
			identity.MailPolicy{
				TTL:         durationEnv("EMAIL_CODE_TTL", identity.DefaultVerificationTTL),
				Interval:    durationEnv("EMAIL_SEND_INTERVAL", identity.DefaultSendInterval),
				MaxAttempts: intEnv("EMAIL_CODE_MAX_ATTEMPTS", identity.DefaultMaxAttempts),
			})
	} else {
		log.Print("未配置 RESEND_API_KEY，邮箱验证接口将返回 503")
	}

	server := &http.Server{
		Addr: address,
		Handler: httpapi.NewHandler(checkReady, accounts,
			httpapi.WithWorkFiles(files, fileDB),
			httpapi.WithSubmissions(submissions),
			httpapi.WithAccounts(accounts),
			httpapi.WithGrants(access.NewGrants(pool)),
			httpapi.WithAssignments(assignment.New(pool)),
		),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       time.Minute,
	}
	shutdownDone := make(chan struct{})
	shutdownCtx, stopShutdown := context.WithCancel(context.Background())
	defer func() { stopShutdown(); <-shutdownDone }()
	go func() {
		defer close(shutdownDone)
		select {
		case <-lifetime.Done():
		case <-shutdownCtx.Done():
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			_ = server.Close()
		}
	}()

	log.Printf("研改 API listening on %s", address)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// durationEnv 读取正的时间间隔，缺省或非法时回退默认值。
func durationEnv(name string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed <= 0 {
		log.Printf("%s 配置无效，使用默认值 %s", name, fallback)
		return fallback
	}
	return parsed
}

// intEnv 读取正整数配置，缺省或非法时回退默认值。
func intEnv(name string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		log.Printf("%s 配置无效，使用默认值 %d", name, fallback)
		return fallback
	}
	return parsed
}
