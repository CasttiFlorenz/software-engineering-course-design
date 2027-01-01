package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/httpapi"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/identity"
	"github.com/jackc/pgx/v5"
)

func testCourseMembers(t *testing.T, db *pgx.Conn) {
	ctx := t.Context()
	must(t, execute(ctx, db, "migrate"))
	for _, row := range testRoster {
		t.Setenv("YANGAI_TEST_PASSWORD_"+row.login, rand.Text())
	}
	must(t, execute(ctx, db, "seed-test"))
	_, err := db.Exec(ctx, `UPDATE accounts SET must_change=false, activation_state='active',
        email=lower(login)||'@example.invalid', email_verified_at=now() WHERE login IN ('T','A','X')`)
	must(t, err)
	var otherHash string
	must(t, db.QueryRow(ctx, `SELECT password_hash FROM accounts WHERE login='X'`).Scan(&otherHash))

	service := identity.New(db)
	token, teacher, err := service.Login(ctx, "T", os.Getenv("YANGAI_TEST_PASSWORD_T"), "")
	must(t, err)
	studentToken, _, err := service.Login(ctx, "A", os.Getenv("YANGAI_TEST_PASSWORD_A"), "")
	must(t, err)
	courseID := teacher.Courses[0].CourseID
	handler := httpapi.NewHandler(func(context.Context) error { return nil }, service, httpapi.WithMembers(service))
	base := fmt.Sprintf("/api/courses/%d/members", courseID)

	send := func(method, path, auth, contentType string, body []byte, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Header.Set("Content-Type", contentType)
		r.Header.Set("Origin", "http://example.com")
		if auth != "" {
			r.AddCookie(&http.Cookie{Name: "SESSION", Value: auth})
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		if rec.Code != status || (status < 300 && rec.Header().Get("Cache-Control") != "no-store") {
			t.Fatalf("%s %s status %d, expected %d", method, path, rec.Code, status)
		}
		return rec
	}
	add := func(login, name string, expected int) identity.Enrollment {
		t.Helper()
		data, err := json.Marshal(identity.StudentInput{Login: login, Name: name})
		must(t, err)
		rec := send(http.MethodPost, base, token, "application/json", data, expected)
		var out identity.Enrollment
		if expected == 200 {
			must(t, json.Unmarshal(rec.Body.Bytes(), &out))
		}
		return out
	}
	importRoster := func(csv string, expected int) []identity.ImportRow {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		file, err := writer.CreateFormFile("file", "roster.csv")
		must(t, err)
		_, err = file.Write([]byte(csv))
		must(t, err)
		must(t, writer.Close())
		rec := send(http.MethodPost, base+"/import", token, writer.FormDataContentType(), body.Bytes(), expected)
		var out struct{ Rows []identity.ImportRow }
		if expected == 200 {
			must(t, json.Unmarshal(rec.Body.Bytes(), &out))
		}
		return out.Rows
	}
	send(http.MethodGet, base, "", "", nil, 401)
	send(http.MethodGet, base, studentToken, "", nil, 403)
	add("T", "教师 T", 409)
	add("X", "更改姓名", 409)
	first := add("0007", "新学生", 200)
	repeat := add("0007", "新学生", 200)
	if first.Outcome != "created" || first.TemporaryPassword == "" || repeat.MemberID != first.MemberID ||
		repeat.Outcome != "existing" || repeat.TemporaryPassword != "" {
		t.Fatal("single enrollment did not return the credential only once")
	}

	importRoster("login,name\n0088,不应写入\n0089,\"损坏", 400)
	check(t, db, `SELECT NOT EXISTS(SELECT FROM accounts WHERE login='0088')`)
	rows := importRoster("login,name\n0008,导入学生\n0008,重复\n0009,\nX,学生 X\n", 200)
	if len(rows) != 4 || rows[0].Result == nil || rows[0].Result.Outcome != "created" ||
		rows[0].Result.TemporaryPassword == "" || rows[0].Result.TemporaryPassword == first.TemporaryPassword ||
		rows[1].RowNo != 3 || rows[1].Reason != "DUPLICATE_ROW" || rows[2].Reason != "MISSING_FIELD" ||
		rows[3].Result == nil || rows[3].Result.Outcome != "linked" || rows[3].Result.TemporaryPassword != "" {
		t.Fatal("CSV results did not match expected outcomes")
	}
	linked := rows[3].Result
	var currentHash string
	must(t, db.QueryRow(ctx, `SELECT password_hash FROM accounts WHERE login='X' AND email='x@example.invalid'`).Scan(&currentHash))
	if currentHash != otherHash {
		t.Fatal("linking changed the existing password")
	}
	memberPath := func(memberID int64) string { return fmt.Sprintf("%s/%d", base, memberID) }
	send(http.MethodPost, memberPath(linked.MemberID)+"/temporary-password", token, "", nil, 409)
	send(http.MethodDelete, memberPath(linked.MemberID), token, "", nil, 204)
	_, x, err := service.Login(ctx, "X", os.Getenv("YANGAI_TEST_PASSWORD_X"), "")
	must(t, err)
	if len(x.Courses) != 1 || x.Courses[0].CourseID == courseID {
		t.Fatal("removal did not preserve the other course")
	}
	rejoin := add("X", "学生 X", 200)
	if rejoin.MemberID != linked.MemberID || rejoin.TemporaryPassword != "" || rejoin.Outcome != "linked" {
		t.Fatal("rejoining must reuse the stopped membership and retain credentials")
	}

	oldToken, view, err := service.Login(ctx, "0007", first.TemporaryPassword, "")
	must(t, err)
	if view.Activation != identity.ActivationMustChange {
		t.Fatal("new account should require password change")
	}
	newSession, _, err := service.ChangePassword(ctx, oldToken, first.TemporaryPassword, rand.Text(), nil)
	must(t, err)
	_, err = db.Exec(ctx, `INSERT INTO email_verifications
        (account_id,group_id,purpose,target_email,code_hash,created_at,expires_at)
        SELECT id,gen_random_uuid(),'activate','new@example.invalid','hash',now(),now()+interval '5 minutes'
        FROM accounts WHERE login='0007'`)
	must(t, err)
	res := send(http.MethodPost, memberPath(first.MemberID)+"/temporary-password", token, "", nil, 200)
	var reset struct{ TemporaryPassword string }
	must(t, json.Unmarshal(res.Body.Bytes(), &reset))
	if reset.TemporaryPassword == "" || reset.TemporaryPassword == first.TemporaryPassword {
		t.Fatal("reset must issue a new temporary password")
	}
	if _, err := service.Resolve(ctx, newSession); !errors.Is(err, identity.ErrSessionInvalid) {
		t.Fatal("reset must revoke the student's old session")
	}
	check(t, db, `SELECT count(*)=1 AND bool_and(invalidated_at IS NOT NULL) FROM email_verifications`)
	if _, _, err := service.Login(ctx, "0007", first.TemporaryPassword, ""); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatal("previous password remains valid")
	}
	_, view, err = service.Login(ctx, "0007", reset.TemporaryPassword, "")
	must(t, err)
	if view.Activation != identity.ActivationMustChange {
		t.Fatal("temporary password did not restrict the new session")
	}
	reloaded := send(http.MethodGet, base, token, "", nil, 200)
	if bytes.Contains(reloaded.Body.Bytes(), []byte(reset.TemporaryPassword)) ||
		bytes.Contains(reloaded.Body.Bytes(), []byte("x@example.invalid")) {
		t.Fatal("list leaked password or email")
	}

	t.Run("activation-commits-before-reset", func(t *testing.T) {
		testActivationWinsReset(t, db, teacher.AccountID, courseID, rows[0].Result.MemberID)
	})
}

func testActivationWinsReset(t *testing.T, db *pgx.Conn, teacher, course, member int64) {
	ctx := t.Context()
	other, err := pgx.ConnectConfig(ctx, db.Config().Copy())
	must(t, err)
	defer other.Close(context.Background())
	tx, err := db.Begin(ctx)
	must(t, err)
	defer tx.Rollback(context.Background())
	var before string
	must(t, tx.QueryRow(ctx, `UPDATE accounts a SET must_change=false, activation_state='active',
        email='activated@example.invalid', email_verified_at=now()
        FROM course_members m WHERE m.id=$1 AND m.account_id=a.id RETURNING a.password_hash`, member).Scan(&before))
	testCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := identity.New(other).ResetTemporaryPassword(testCtx, teacher, course, member)
		result <- err
	}()
	for {
		var isWaiting bool
		must(t, tx.QueryRow(testCtx, `SELECT cardinality(pg_blocking_pids($1)) > 0`, other.PgConn().PID()).Scan(&isWaiting))
		if isWaiting {
			break
		}
		select {
		case err := <-result:
			t.Fatalf("reset completed before activation committed: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
	}
	must(t, tx.Commit(ctx))
	if err := <-result; !errors.Is(err, identity.ErrMemberConflict) {
		t.Fatalf("reset should reject a newly activated student: %v", err)
	}
	var after string
	must(t, db.QueryRow(ctx, `SELECT a.password_hash FROM accounts a JOIN course_members m ON m.account_id=a.id
        WHERE m.id=$1 AND a.activation_state='active' AND a.email='activated@example.invalid'`, member).Scan(&after))
	if before != after {
		t.Fatal("reset replaced the activated student's credentials")
	}
}
