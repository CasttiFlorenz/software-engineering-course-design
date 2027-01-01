package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/httpapi"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/identity"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/storage"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/submission"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AT-02 / IT-08: exercise the real session middleware, private store and PostgreSQL.
func testSubmissionAPI(t *testing.T, db *pgx.Conn) {
	ctx := t.Context()
	must(t, execute(ctx, db, "migrate"))
	for _, m := range testRoster {
		t.Setenv("YANGAI_TEST_PASSWORD_"+m.login, rand.Text())
	}
	must(t, execute(ctx, db, "seed-test"))
	exec := func(sql string) { t.Helper(); _, err := db.Exec(ctx, sql); must(t, err) }
	exec(`UPDATE accounts SET must_change=false,activation_state='active',email=lower(login)||'@example.invalid',email_verified_at=now();
 INSERT INTO requirement_formats SELECT id,'txt' FROM assignment_requirement_versions;
 UPDATE assignment_requirement_versions SET max_size_bytes=32`)
	var id int64
	must(t, db.QueryRow(ctx, "SELECT assignment_id FROM assignment_requirement_versions WHERE title='作业甲'").Scan(&id))
	cfg, err := pgxpool.ParseConfig("")
	must(t, err)
	cfg.ConnConfig = db.Config()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	must(t, err)
	defer pool.Close()
	store, err := storage.New(t.TempDir())
	must(t, err)
	svc := submission.New(pool, store)
	sessions := identity.New(pool)
	handler := httpapi.NewHandler(func(context.Context) error { return nil }, sessions, httpapi.WithAccounts(sessions), httpapi.WithSubmissions(svc))
	tokens := map[string]string{}
	for _, login := range []string{"A", "B", "T", "X"} {
		token, _, err := sessions.Login(ctx, login, os.Getenv("YANGAI_TEST_PASSWORD_"+login), "")
		must(t, err)
		tokens[login] = token
	}
	first := fmt.Sprintf("/api/assignments/%d/submissions", id)
	me := first + "/me"
	request := func(user, path, key, name, data, base string) *http.Request {
		t.Helper()
		r := httptest.NewRequest("GET", path, nil)
		if name != "" {
			var buf bytes.Buffer
			w := multipart.NewWriter(&buf)
			f, err := w.CreateFormFile("file", name)
			must(t, err)
			_, err = f.Write([]byte(data))
			must(t, err)
			if base != "" {
				must(t, w.WriteField("baseVersion", base))
			}
			must(t, w.Close())
			r = httptest.NewRequest("POST", path, &buf)
			r.Header.Set("Content-Type", w.FormDataContentType())
			r.Header.Set("Idempotency-Key", key)
		}
		if user != "" {
			r.AddCookie(&http.Cookie{Name: "SESSION", Value: tokens[user]})
		}
		return r
	}
	send := func(r *http.Request) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	expect := func(w *httptest.ResponseRecorder, code int) []byte {
		t.Helper()
		if w.Code != code {
			t.Fatalf("want %d got %d %s", code, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	read := func(user, path string, code int) []byte {
		t.Helper()
		return expect(send(request(user, path, "", "", "", "")), code)
	}
	type receipt struct {
		ReceiptID, SubmissionID, AssignmentID int64
		VersionNo, SealedVersionNo            int
		FileName, Status                      string
		SubmittedAt                           time.Time
	}
	decode := func(data []byte) receipt {
		t.Helper()
		var out receipt
		must(t, json.Unmarshal(data, &out))
		if out.ReceiptID == 0 || out.SubmissionID == 0 || out.AssignmentID != id || out.SubmittedAt.IsZero() {
			t.Fatalf("incomplete receipt %s", data)
		}
		return out
	}
	read("", me, 401)
	read("A", me, 404)
	for _, u := range []string{"T", "X"} {
		expect(send(request(u, first, "deny", "a.txt", "one", "")), 403)
	}
	expect(send(request("A", first, "", "a.txt", "one", "")), 400)
	expect(send(request("A", first, "too-big", "a.txt", string(bytes.Repeat([]byte("x"), 33)), "")), 413)
	// A failed receipt INSERT must roll back every business record.
	exec("ALTER TABLE submission_receipts ADD CONSTRAINT reject_receipt CHECK(false)")
	expect(send(request("A", first, "rollback", "a.txt", "one", "")), 500)
	exec("ALTER TABLE submission_receipts DROP CONSTRAINT reject_receipt")
	check(t, db, "SELECT NOT EXISTS (SELECT FROM work_versions) AND NOT EXISTS (SELECT FROM submission_records)")
	submit := func() *http.Request { return request("A", first, "one", "报告.txt", "one", "") }
	// Two connections may race before either has persisted its replay record.
	race := func(a, b *http.Request) (*httptest.ResponseRecorder, *httptest.ResponseRecorder) {
		ch := make(chan *httptest.ResponseRecorder, 2)
		go func() { ch <- send(a) }()
		go func() { ch <- send(b) }()
		return <-ch, <-ch
	}
	a, b := race(submit(), submit())
	one := decode(expect(a, 201))
	if one != decode(expect(b, 201)) || one.VersionNo != 1 || one.FileName != "报告.txt" || one.Status != "submitted" {
		t.Fatal("concurrent replay changed receipt")
	}
	expect(send(request("A", first, "one", "报告.txt", "different", "")), 409)
	expect(send(request("A", first, "another", "a.txt", "one", "")), 409)
	versions := fmt.Sprintf("/api/submissions/%d/versions", one.SubmissionID)
	read("B", me, 404)
	read("B", versions, 403)
	expect(send(request("B", versions, "deny", "b.txt", "two", "1")), 403)
	expect(send(request("A", versions, "bad", "b.docx", "two", "1")), 415)
	if decode(read("A", me, 200)) != one {
		t.Fatal("failed replacement changed receipt")
	}
	replace := func(key string) *http.Request { return request("A", versions, key, "new.txt", key, "1") }
	a, b = race(replace("two"), replace("other"))
	if a.Code == 409 {
		a, b = b, a
	}
	expect(b, 409)
	two := decode(expect(a, 201))
	if two.VersionNo != 2 || two.ReceiptID == one.ReceiptID || two.SubmissionID != one.SubmissionID || two != decode(read("A", me, 200)) {
		t.Fatal("wrong replacement receipt")
	}
	var history []struct {
		VersionNo int
		IsCurrent bool
	}
	must(t, json.Unmarshal(read("A", versions, 200), &history))
	if len(history) != 2 || history[0].VersionNo != 2 || !history[0].IsCurrent || history[1].VersionNo != 1 || history[1].IsCurrent {
		t.Fatal(history)
	}
	// Advance the deadline during the file read, after preflight and before the final lock.
	var account int64
	must(t, db.QueryRow(ctx, "SELECT id FROM accounts WHERE login='A'").Scan(&account))
	stream := io.MultiReader(bytes.NewBufferString("third"), endUpload(func() {
		exec("UPDATE assignment_requirement_versions SET deadline=clock_timestamp()-interval '1 second'")
	}))
	if _, err := svc.Replace(ctx, account, one.SubmissionID, 2, "cross", "third.txt", stream); err == nil || err.Error() != "DEADLINE_PASSED" {
		t.Fatalf("replacement crossing cutoff: %v", err)
	}
	for range 2 {
		_, err := submission.New(pool, store).SealDue(ctx)
		must(t, err)
		works, err := svc.Sealed(ctx, id)
		must(t, err)
		if len(works) != 1 || works[0].SubmissionID != one.SubmissionID || works[0].WorkVersionID == 0 {
			t.Fatal(works)
		}
	}
	expect(send(request("A", versions, "late", "late.txt", "late", "2")), 409)
	if decode(expect(send(submit()), 201)) != one {
		t.Fatal("lost response must replay the original receipt after sealing")
	}
	sealed := decode(read("A", me, 200))
	if sealed.Status != "sealed" || sealed.SealedVersionNo != 2 || sealed.ReceiptID != two.ReceiptID || !sealed.SubmittedAt.Equal(two.SubmittedAt) {
		t.Fatal(sealed)
	}
	check(t, db, `SELECT (SELECT count(*) FROM submission_receipts)=2 AND (SELECT count(*) FROM work_versions)=2 AND
 (SELECT count(*) FROM submission_records)=1 AND EXISTS(SELECT FROM submission_records s JOIN work_versions v ON v.id=s.sealed_version_id WHERE v.version_no=2 AND s.current_version_id=v.id)`)
}

type endUpload func()

func (finish endUpload) Read([]byte) (int, error) {
	finish()
	return 0, io.EOF
}
