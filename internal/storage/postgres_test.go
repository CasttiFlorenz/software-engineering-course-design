package storage_test

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/httpapi"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/identity"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/storage"
	"github.com/CasttiFlorenz/software-engineering-course-design/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

func require(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if os.Getenv("YANGAI_DB_INTEGRATION") != "1" {
		t.Skip("set YANGAI_DB_INTEGRATION=1 and use a standalone PostgreSQL test cluster")
	}
	if !strings.HasSuffix(os.Getenv("PGDATABASE"), "_test") {
		t.Fatal("PGDATABASE must end with _test")
	}
	admin, err := pgx.Connect(t.Context(), "")
	require(t, err)
	t.Cleanup(func() { admin.Close(context.Background()) })
	cfg := admin.Config().Copy()
	cfg.Database = "storage_" + strings.ToLower(rand.Text()) + "_test"
	name := pgx.Identifier{cfg.Database}.Sanitize()
	_, err = admin.Exec(t.Context(), "CREATE DATABASE "+name)
	require(t, err)
	t.Cleanup(func() { _, err := admin.Exec(context.Background(), "DROP DATABASE "+name); require(t, err) })
	poolConfig, err := pgxpool.ParseConfig(cfg.ConnString())
	require(t, err)
	poolConfig.MaxConns = 8
	pool, err := pgxpool.NewWithConfig(t.Context(), poolConfig)
	require(t, err)
	t.Cleanup(pool.Close)
	require(t, pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error { return migrations.Apply(t.Context(), tx) }))
	return pool
}

type fixture struct{ author, other, outsider, teacher, member, assignment, requirement, submission int64 }

func seed(t *testing.T, db *pgxpool.Pool) fixture {
	t.Helper()
	ctx := t.Context()
	var f fixture
	var course, outsideCourse int64
	require(t, db.QueryRow(ctx, "INSERT INTO courses(code,name) VALUES($1,'测试班') RETURNING id", rand.Text()).Scan(&course))
	require(t, db.QueryRow(ctx, "INSERT INTO courses(code,name) VALUES($1,'外班') RETURNING id", rand.Text()).Scan(&outsideCourse))
	hash, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	require(t, err)
	var teacherMember int64
	for _, actor := range []struct {
		account *int64
		course  int64
		role    string
		member  *int64
	}{
		{&f.author, course, "student", &f.member}, {&f.other, course, "student", nil},
		{&f.outsider, outsideCourse, "student", nil}, {&f.teacher, course, "teacher", &teacherMember},
	} {
		require(t, db.QueryRow(ctx, `INSERT INTO accounts(login,name,password_hash,must_change,activation_state,email,email_verified_at)
            VALUES($1,'测试成员',$2,false,'active',$1 || '@example.invalid',now()) RETURNING id`, rand.Text(), string(hash)).Scan(actor.account))
		var member int64
		require(t, db.QueryRow(ctx, `INSERT INTO course_members(course_id,account_id,role) VALUES($1,$2,$3) RETURNING id`, actor.course, *actor.account, actor.role).Scan(&member))
		if actor.member != nil {
			*actor.member = member
		}
	}
	require(t, db.QueryRow(ctx, `INSERT INTO assignments(course_id,allow_replacement,draft_content) VALUES($1,true,'{}') RETURNING id`, course).Scan(&f.assignment))
	require(t, db.QueryRow(ctx, `INSERT INTO assignment_requirement_versions(course_id,assignment_id,version_no,title,description,deadline,timezone,max_size_bytes,published_by_member_id)
		VALUES($1,$2,1,'测试作业','独立测试',now()+interval '1 day','Asia/Shanghai',1024,$3) RETURNING id`, course, f.assignment, teacherMember).Scan(&f.requirement))
	_, err = db.Exec(ctx, `INSERT INTO requirement_formats VALUES($1,'txt'),($1,'pdf')`, f.requirement)
	require(t, err)
	_, err = db.Exec(ctx, `UPDATE assignments SET draft_content=NULL,current_requirement_version_id=$2 WHERE id=$1`, f.assignment, f.requirement)
	require(t, err)
	require(t, db.QueryRow(ctx, `INSERT INTO submission_records(course_id,assignment_id,author_member_id) VALUES($1,$2,$3) RETURNING id`, course, f.assignment, f.member).Scan(&f.submission))
	return f
}

type queryRow interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func fmtPath(id int64) string { return "/api/work-versions/" + strconv.FormatInt(id, 10) + "/file" }

type uncertainCommitDB struct {
	*pgxpool.Pool
	commit bool
}
type uncertainCommitTx struct {
	pgx.Tx
	commit bool
}

func (d uncertainCommitDB) Begin(ctx context.Context) (pgx.Tx, error) {
	tx, err := d.Pool.Begin(ctx)
	return uncertainCommitTx{tx, d.commit}, err
}

func (tx uncertainCommitTx) Commit(ctx context.Context) error {
	if tx.commit {
		if err := tx.Tx.Commit(ctx); err != nil {
			return err
		}
	} else {
		if err := tx.Tx.Rollback(ctx); err != nil {
			return err
		}
	}
	return errors.New("injected lost commit acknowledgement")
}

func version(t *testing.T, db queryRow, f fixture, file storage.StoredFile, number int) int64 {
	t.Helper()
	var id int64
	require(t, db.QueryRow(t.Context(), `INSERT INTO work_versions(assignment_id,submission_record_id,requirement_version_id,version_no,submitted_at,file_name,file_format,file_size,storage_key,request_key)
		VALUES($1,$2,$3,$4,now(),'author-real-name.txt','txt',$5,$6,$7) RETURNING id`,
		f.assignment, f.submission, f.requirement, number, file.Bytes, file.Key, rand.Text()).Scan(&id))
	return id
}

func saveFile(t *testing.T, repo *storage.Postgres, store *storage.Store, body string) storage.StoredFile {
	t.Helper()
	file, err := repo.Save(t.Context(), store, "author-real-name.txt", strings.NewReader(body), storage.Limits{MaxBytes: 1024, AllowedExtensions: []string{"txt", "pdf"}})
	require(t, err)
	return file
}

func exists(t *testing.T, store *storage.Store, file storage.StoredFile, want bool) {
	t.Helper()
	got, err := store.Exists(t.Context(), file.Key)
	require(t, err)
	if got != want {
		t.Fatalf("exists=%v want %v", got, want)
	}
}

func TestStoragePostgres(t *testing.T) {
	db := testPool(t)
	t.Run("authorized-downloads-and-live-revocation", func(t *testing.T) {
		f := seed(t, db)
		directory := t.TempDir()
		store, err := storage.New(directory)
		require(t, err)
		defer store.Close()
		repo := storage.NewPostgres(db)
		file := saveFile(t, repo, store, "完整原文\r\nprivate body")
		v := version(t, db, f, file, 1)
		sessions := identity.New(db)
		h := httpapi.NewHandler(func(context.Context) error { return nil }, sessions, httpapi.WithWorkFiles(store, repo))
		tokens := map[int64]string{}
		for _, id := range []int64{f.author, f.other, f.outsider, f.teacher} {
			var login string
			require(t, db.QueryRow(t.Context(), `SELECT login FROM accounts WHERE id=$1`, id).Scan(&login))
			token, _, err := sessions.Login(t.Context(), login, "test-password", "")
			require(t, err)
			tokens[id] = token
		}
		request := func(token string, status int) *httptest.ResponseRecorder {
			t.Helper()
			r := httptest.NewRequest("GET", fmtPath(v), nil)
			if token != "" {
				r.AddCookie(&http.Cookie{Name: "SESSION", Value: token})
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != status {
				t.Fatalf("download: %d %s; want %d", w.Code, w.Body.String(), status)
			}
			if status != 200 && (strings.Contains(w.Body.String(), "private body") || strings.Contains(w.Body.String(), file.Key)) {
				t.Fatal("private data leaked")
			}
			return w
		}
		w := request(tokens[f.author], 200)
		if w.Body.String() != "完整原文\r\nprivate body" || strings.Contains(w.Header().Get("Content-Disposition"), "author-real-name") || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal(w.Header(), w.Body.String())
		}
		for _, id := range []int64{f.other, f.outsider, f.teacher} {
			request(tokens[id], 403)
		}
		request("", 401)
		_, err = db.Exec(t.Context(), `UPDATE accounts SET active=false WHERE id=$1`, f.author)
		require(t, err)
		request(tokens[f.author], 401)
		_, err = db.Exec(t.Context(), `UPDATE accounts SET active=true WHERE id=$1`, f.author)
		require(t, err)
		_, err = db.Exec(t.Context(), `UPDATE course_members SET active=false WHERE id=$1`, f.member)
		require(t, err)
		request(tokens[f.author], 403)
		_, err = db.Exec(t.Context(), `UPDATE course_members SET active=true WHERE id=$1`, f.member)
		require(t, err)
		request(tokens[f.author], 200)
		_, err = db.Exec(t.Context(), `UPDATE accounts SET activation_state='must_change' WHERE id=$1`, f.author)
		require(t, err)
		request(tokens[f.author], 403)
		_, err = db.Exec(t.Context(), `UPDATE accounts SET activation_state='active' WHERE id=$1`, f.author)
		require(t, err)
		require(t, sessions.Logout(t.Context(), tokens[f.author]))
		request(tokens[f.author], 401)
		// Missing content is an error, never a successful empty download.
		require(t, os.Remove(filepath.Join(directory, filepath.FromSlash(file.Key))))
		var login string
		require(t, db.QueryRow(t.Context(), `SELECT login FROM accounts WHERE id=$1`, f.author).Scan(&login))
		token, _, err := sessions.Login(t.Context(), login, "test-password", "")
		require(t, err)
		request(token, 503)
	})
	t.Run("database-rollback-retains-old-version-and-no-receipt", func(t *testing.T) {
		f := seed(t, db)
		store, err := storage.New(t.TempDir())
		require(t, err)
		defer store.Close()
		repo := storage.NewPostgres(db)
		old := saveFile(t, repo, store, "valid first version")
		oldID := version(t, db, f, old, 1)
		_, err = db.Exec(t.Context(), `INSERT INTO submission_receipts(work_version_id) VALUES($1)`, oldID)
		require(t, err)
		_, err = db.Exec(t.Context(), `UPDATE submission_records SET current_version_id=$2 WHERE id=$1`, f.submission, oldID)
		require(t, err)
		fresh := saveFile(t, repo, store, "replacement before transaction fails")
		tx, err := db.Begin(t.Context())
		require(t, err)
		newID := version(t, tx, f, fresh, 2)
		_, err = tx.Exec(t.Context(), `INSERT INTO submission_receipts(work_version_id) VALUES($1)`, newID)
		require(t, err)
		_, err = tx.Exec(t.Context(), `UPDATE submission_records SET current_version_id=$2 WHERE id=$1`, f.submission, newID)
		require(t, err)
		_, err = tx.Exec(t.Context(), `SELECT 1/0`)
		if err == nil {
			t.Fatal("fault injection failed")
		}
		require(t, tx.Rollback(t.Context()))
		removed, err := store.Discard(t.Context(), fresh.Key, repo)
		require(t, err)
		if !removed {
			t.Fatal("orphan retained")
		}
		removed, err = store.Discard(t.Context(), old.Key, repo)
		require(t, err)
		if removed {
			t.Fatal("referenced original deleted")
		}
		exists(t, store, old, true)
		exists(t, store, fresh, false)
		var count int
		require(t, db.QueryRow(t.Context(), `SELECT count(*) FROM submission_receipts WHERE work_version_id IN ($1,$2)`, oldID, newID).Scan(&count))
		if count != 1 {
			t.Fatal("rollback left a receipt")
		}
		var current int64
		require(t, db.QueryRow(t.Context(), `SELECT current_version_id FROM submission_records WHERE id=$1`, f.submission).Scan(&current))
		if current != oldID {
			t.Fatal("rollback replaced the current version")
		}
	})
	t.Run("metadata-write-failure-retains-original", func(t *testing.T) {
		f := seed(t, db)
		directory := t.TempDir()
		store, err := storage.New(directory)
		require(t, err)
		defer store.Close()
		repo := storage.NewPostgres(db)
		old := saveFile(t, repo, store, "old")
		version(t, db, f, old, 1)
		_, err = db.Exec(t.Context(), `CREATE FUNCTION reject_file() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected metadata failure'; END $$;
		CREATE TRIGGER reject_file BEFORE INSERT ON stored_files FOR EACH ROW EXECUTE FUNCTION reject_file()`)
		require(t, err)
		file, err := repo.Save(t.Context(), store, "new.txt", strings.NewReader("new"), storage.Limits{MaxBytes: 3, AllowedExtensions: []string{"txt"}})
		if err == nil || file.Key != "" {
			t.Fatal("failed metadata write returned success")
		}
		_, err = db.Exec(t.Context(), `DROP TRIGGER reject_file ON stored_files; DROP FUNCTION reject_file()`)
		require(t, err)
		n, err := store.Cleanup(t.Context(), time.Now().Add(time.Hour), repo)
		require(t, err)
		if n != 1 {
			t.Fatalf("cleaned %d, want 1 orphan", n)
		}
		exists(t, store, old, true)
	})
	t.Run("in-flight-reference-blocks-cleanup-across-connections", func(t *testing.T) {
		f := seed(t, db)
		store, err := storage.New(t.TempDir())
		require(t, err)
		defer store.Close()
		repo := storage.NewPostgres(db)
		file := saveFile(t, repo, store, "pending reference")
		tx, err := db.Begin(t.Context())
		require(t, err)
		defer tx.Rollback(context.Background())
		version(t, tx, f, file, 1)
		short, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
		defer cancel()
		removed, err := store.Discard(short, file.Key, repo)
		if removed || err == nil {
			t.Fatal("cleanup crossed an uncommitted FK reference", removed, err)
		}
		exists(t, store, file, true)
		require(t, tx.Commit(t.Context()))
		removed, err = store.Discard(t.Context(), file.Key, repo)
		require(t, err)
		if removed {
			t.Fatal("committed reference removed")
		}
	})
	t.Run("retired-object-rejects-late-reference", func(t *testing.T) {
		f := seed(t, db)
		store, err := storage.New(t.TempDir())
		require(t, err)
		defer store.Close()
		repo := storage.NewPostgres(db)
		file := saveFile(t, repo, store, "unclaimed")
		removed, err := store.Discard(t.Context(), file.Key, repo)
		require(t, err)
		if !removed {
			t.Fatal("orphan not retired")
		}
		_, err = db.Exec(t.Context(), `INSERT INTO work_versions(assignment_id,submission_record_id,requirement_version_id,version_no,submitted_at,file_name,file_format,file_size,storage_key,request_key)
		VALUES($1,$2,$3,1,now(),'work.txt','txt',$4,$5,'late')`, f.assignment, f.submission, f.requirement, file.Bytes, file.Key)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
			t.Fatalf("late reference was not rejected: %v", err)
		}
	})
	t.Run("cross-process-upload-lease", func(t *testing.T) {
		directory := t.TempDir()
		writer, err := storage.New(directory)
		require(t, err)
		defer writer.Close()
		scanner, err := storage.New(directory)
		require(t, err)
		defer scanner.Close()
		repo := storage.NewPostgres(db)
		reader, pipe := io.Pipe()
		defer reader.Close()
		defer pipe.Close()
		done := make(chan error, 1)
		go func() {
			_, err := repo.Save(t.Context(), writer, "work.txt", reader, storage.Limits{MaxBytes: 20, AllowedExtensions: []string{"txt"}})
			done <- err
		}()
		_, err = pipe.Write([]byte("partial"))
		require(t, err)
		candidates, err := filepath.Glob(filepath.Join(directory, "staging", "*"))
		require(t, err)
		if len(candidates) != 1 {
			t.Fatal(candidates)
		}
		old := time.Now().Add(-48 * time.Hour)
		require(t, os.Chtimes(candidates[0], old, old))
		short, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
		n, err := scanner.Cleanup(short, time.Now(), repo)
		cancel()
		if n != 0 || err == nil {
			t.Fatal("scanner crossed another store's active upload", n, err)
		}
		if _, err := os.Stat(candidates[0]); err != nil {
			t.Fatal("active file deleted", err)
		}
		require(t, pipe.Close())
		require(t, <-done)
	})
	t.Run("database-unavailable-retains-file-and-retries", func(t *testing.T) {
		store, err := storage.New(t.TempDir())
		require(t, err)
		defer store.Close()
		repo := storage.NewPostgres(db)
		file := saveFile(t, repo, store, "preserve until recheck")
		broken, err := pgxpool.NewWithConfig(t.Context(), db.Config())
		require(t, err)
		broken.Close()
		removed, err := store.Discard(t.Context(), file.Key, storage.NewPostgres(broken))
		if removed || err == nil {
			t.Fatal(removed, err)
		}
		exists(t, store, file, true)
		removed, err = store.Discard(t.Context(), file.Key, repo)
		require(t, err)
		if !removed {
			t.Fatal("retry did not reclaim orphan")
		}
	})
	t.Run("unknown-cleanup-commit-retains-content", func(t *testing.T) {
		for _, committed := range []bool{false, true} {
			store, err := storage.New(t.TempDir())
			require(t, err)
			repo := storage.NewPostgres(db)
			file := saveFile(t, repo, store, "uncertain retirement")
			uncertain := storage.NewPostgres(uncertainCommitDB{db, committed})
			removed, err := store.Discard(t.Context(), file.Key, uncertain)
			if removed || err == nil {
				t.Fatal("unknown outcome deleted content", removed, err)
			}
			exists(t, store, file, true)
			removed, err = store.Discard(t.Context(), file.Key, repo)
			require(t, err)
			if !removed {
				t.Fatal("known retry failed")
			}
			require(t, store.Close())
		}
	})
	t.Run("other-version-foreign-key-protects-content", func(t *testing.T) {
		store, err := storage.New(t.TempDir())
		require(t, err)
		defer store.Close()
		repo := storage.NewPostgres(db)
		file := saveFile(t, repo, store, "future revision reference")
		_, err = db.Exec(t.Context(), `CREATE TABLE test_revision_file_refs(storage_key text REFERENCES stored_files)`)
		require(t, err)
		_, err = db.Exec(t.Context(), `INSERT INTO test_revision_file_refs VALUES($1)`, file.Key)
		require(t, err)
		removed, err := store.Discard(t.Context(), file.Key, repo)
		require(t, err)
		if removed {
			t.Fatal("another FK reference was deleted")
		}
		exists(t, store, file, true)
		_, err = db.Exec(t.Context(), `DROP TABLE test_revision_file_refs`)
		require(t, err)
	})
}
