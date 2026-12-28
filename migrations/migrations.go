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
		version, _, _ := strings.Cut(name, "_")
		data, err := scripts.ReadFile(name)
		if err != nil {
			return err
		}
		// Git may check out the same script as CRLF on Windows and LF in CI.
		sql := strings.ReplaceAll(string(data), "\r\n", "\n")
		checksum := fmt.Sprintf("%x", sha256.Sum256([]byte(sql)))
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
