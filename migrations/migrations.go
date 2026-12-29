// Package migrations embeds the numbered PostgreSQL scripts used by cmd/db.
package migrations

import (
	"context"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

//go:embed *.up.sql
var scripts embed.FS

func readScript(name string) (version, sql, checksum string, err error) {
	data, err := scripts.ReadFile(name)
	if err != nil {
		return "", "", "", err
	}
	version, _, _ = strings.Cut(name, "_")
	// Git may check out the same script as CRLF on Windows and LF in CI.
	sql = strings.ReplaceAll(string(data), "\r\n", "\n")
	return version, sql, fmt.Sprintf("%x", sha256.Sum256([]byte(sql))), nil
}

// Verify checks the ledger without applying or repairing migrations.
func Verify(ctx context.Context, conn *pgx.Conn) error {
	rows, err := conn.Query(ctx, "SELECT version, checksum FROM schema_migrations")
	if err != nil {
		return err
	}
	defer rows.Close()
	applied := make(map[string]string)
	for rows.Next() {
		var version, checksum string
		if err := rows.Scan(&version, &checksum); err != nil {
			return err
		}
		applied[version] = checksum
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return verifyLedger(applied)
}

func verifyLedger(applied map[string]string) error {
	entries, err := scripts.ReadDir(".")
	if err != nil {
		return err
	}
	if len(applied) != len(entries) {
		return errors.New("数据库迁移版本与服务版本不匹配")
	}
	for _, entry := range entries {
		version, _, checksum, err := readScript(entry.Name())
		if err != nil {
			return err
		}
		if applied[version] != checksum {
			return fmt.Errorf("数据库迁移 %s 缺失或校验失败", version)
		}
	}
	return nil
}

// Apply runs the scripts and records their versions in the same transaction.
func Apply(ctx context.Context, tx pgx.Tx) error {
	// Serialize concurrent initializations, including creation of the ledger.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(128, 1)"); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
        version text PRIMARY KEY, checksum text NOT NULL,
        applied_at timestamptz NOT NULL DEFAULT now()
    )`); err != nil {
		return err
	}
	entries, err := scripts.ReadDir(".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		version, sql, checksum, err := readScript(name)
		if err != nil {
			return err
		}
		var previous string
		err = tx.QueryRow(ctx, "SELECT checksum FROM schema_migrations WHERE version=$1", version).Scan(&previous)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			if _, err := tx.Exec(ctx, sql); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations(version, checksum) VALUES ($1, $2)", version, checksum); err != nil {
				return err
			}
		case err != nil:
			return err
		case previous != checksum:
			return fmt.Errorf("已执行的迁移 %s 与本地脚本不一致", version)
		}
	}
	return nil
}
