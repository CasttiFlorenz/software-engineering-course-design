package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DB is implemented by pgxpool.Pool. A pool is required when saves, downloads,
// and cleanup run concurrently; a single pgx.Conn is not concurrency safe.
type DB interface {
	Begin(context.Context) (pgx.Tx, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Acquire(context.Context) (*pgxpool.Conn, error)
}

// Postgres uses the existing stored_files and work_versions tables. It never
// creates submission records, versions, or receipts.
type Postgres struct{ db DB }

func NewPostgres(db DB) *Postgres { return &Postgres{db: db} }

func lockObject(ctx context.Context, tx pgx.Tx, key string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 131))`, key)
	return err
}

// Save uploads outside the transaction, then serializes promotion and metadata
// registration with cleanup across processes. Failure returns no usable result;
// orphan files are retained for a later database-checked cleanup, including
// when COMMIT's result is unknown. Callers must not call Save inside their own
// transaction; create the work version and receipt afterwards in one transaction.
func (p *Postgres) Save(ctx context.Context, store *Store, name string, input io.Reader, limits Limits) (StoredFile, error) {
	if p == nil || p.db == nil || store == nil {
		return StoredFile{}, ErrInvalid
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return StoredFile{}, err
	}
	token := hex.EncodeToString(id[:])
	stageKey, finalKey := "staging/"+token, "objects/"+token[:2]+"/"+token
	conn, err := p.db.Acquire(ctx)
	if err != nil {
		return StoredFile{}, err
	}
	// A session lease covers streaming without holding a database transaction.
	// Cleanup uses the same lock namespace, even in another API process. A
	// crashed uploader's database connection releases the lease automatically.
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, key := range []string{stageKey, finalKey} {
			if _, err := conn.Exec(unlockCtx, `SELECT pg_advisory_unlock(hashtextextended($1, 131))`, key); err != nil {
				conn.Hijack().Close(unlockCtx)
				return
			}
		}
		conn.Release()
	}()
	for _, key := range []string{finalKey, stageKey} {
		if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(hashtextextended($1, 131))`, key); err != nil {
			return StoredFile{}, err
		}
	}
	staged, err := store.stage(ctx, name, input, limits, stageKey)
	if err != nil {
		return StoredFile{}, err
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return StoredFile{}, err
	}
	defer tx.Rollback(context.Background())
	saved, err := store.Promote(ctx, staged)
	if err != nil {
		return StoredFile{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO stored_files(storage_key,file_size,media_type,digest) VALUES($1,$2,$3,$4)`,
		saved.Key, saved.Bytes, saved.MediaType, saved.Digest); err != nil {
		return StoredFile{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return StoredFile{}, err
	}
	return saved, nil
}

// WithUnreferenced first retires metadata and commits, THEN removes content.
// The work_versions foreign key conflicts with retirement even when another
// transaction has inserted a reference that is not yet visible. A rollback or
// unknown COMMIT therefore never removes content. Conversely, once retirement
// commits, a late reference fails its FK instead of pointing at a deleted file.
// Future revision tables must also reference stored_files; their FKs then protect
// content without introducing a second, unsynchronized reference registry.
func (p *Postgres) WithUnreferenced(ctx context.Context, key string, remove func() error) (bool, error) {
	if p == nil || p.db == nil || remove == nil {
		return false, ErrInvalid
	}
	tx, err := p.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.Background())
	if err := lockObject(ctx, tx, key); err != nil {
		return false, err
	}
	var referenced bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM work_versions WHERE storage_key=$1)`, key).Scan(&referenced); err != nil {
		return false, err
	}
	if referenced {
		return false, nil
	}
	if _, err := tx.Exec(ctx, `DELETE FROM stored_files WHERE storage_key=$1`, key); err != nil {
		var constraint *pgconn.PgError
		if errors.As(err, &constraint) && constraint.Code == "23503" {
			return false, nil // A concurrent reference or another FK protects it.
		}
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := remove(); err != nil {
		return false, err // Metadata is retired; a later scan retries the file.
	}
	return true, nil
}

// AuthorizeRead implements M1 author access using live membership and ownership,
// not course roles cached in a session. Review-task and submitted-revision
// policies remain with their owning components; an absent policy never grants
// teaching staff blanket access to student work.
func (p *Postgres) AuthorizeRead(ctx context.Context, accountID, versionID int64) (AuthorizedFile, error) {
	if accountID <= 0 {
		return AuthorizedFile{}, ErrUnauthenticated
	}
	if versionID <= 0 {
		return AuthorizedFile{}, ErrInvalid
	}
	var file AuthorizedFile
	err := p.db.QueryRow(ctx, `SELECT f.storage_key,f.media_type
		FROM work_versions v
		JOIN stored_files f ON f.storage_key=v.storage_key
		JOIN submission_records s ON s.id=v.submission_record_id AND s.assignment_id=v.assignment_id
		JOIN assignments a ON a.id=s.assignment_id AND a.course_id=s.course_id
		JOIN course_members m ON m.id=s.author_member_id AND m.course_id=a.course_id
		JOIN accounts u ON u.id=m.account_id
		WHERE v.id=$1 AND u.id=$2 AND u.active AND u.activation_state='active'
		AND m.active AND m.role='student'`, versionID, accountID).Scan(&file.Key, &file.MediaType)
	if errors.Is(err, pgx.ErrNoRows) {
		return AuthorizedFile{}, ErrForbidden
	}
	return file, err
}
