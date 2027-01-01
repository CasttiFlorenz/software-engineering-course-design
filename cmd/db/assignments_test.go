package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/assignment"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/httpapi"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AT-01 / UC-01–03. Two simultaneous requests must use independent connections.
func testAssignmentsAPI(t *testing.T, db *pgx.Conn) {
	ctx := t.Context()
	must(t, execute(ctx, db, "migrate"))
	for _, m := range testRoster {
		t.Setenv("YANGAI_TEST_PASSWORD_"+m.login, rand.Text())
	}
	must(t, execute(ctx, db, "seed-test"))
	_, err := db.Exec(ctx, `UPDATE accounts SET must_change=false,activation_state='active',
 email=lower(login)||'@example.invalid',email_verified_at=now() WHERE login IN ('T','A','X','H')`)
	must(t, err)
	cfg, err := pgxpool.ParseConfig("")
	must(t, err)
	cfg.ConnConfig = db.Config()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	must(t, err)
	defer pool.Close()
	sessions := identity.New(pool)
	handler := httpapi.NewHandler(func(context.Context) error { return nil }, sessions,
		httpapi.WithAccounts(sessions), httpapi.WithAssignments(assignment.New(pool)))
	tokens := map[string]string{}
	for _, login := range []string{"T", "A", "X", "H", "B"} {
		token, _, err := sessions.Login(ctx, login, os.Getenv("YANGAI_TEST_PASSWORD_"+login), "")
		must(t, err)
		tokens[login] = token
	}
	send := func(user, method, path, body string, draftVersion ...string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if len(draftVersion) > 0 {
			req.Header.Set("X-Draft-Version", draftVersion[0])
		}
		if user != "" {
			req.AddCookie(&http.Cookie{Name: "SESSION", Value: tokens[user]})
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	expect := func(user, method, path, body string, want int, draftVersion ...string) string {
		t.Helper()
		rec := send(user, method, path, body, draftVersion...)
		if rec.Code != want {
			t.Fatalf("%s %s %s: got %d want %d: %s", user, method, path, rec.Code, want, rec.Body.String())
		}
		return rec.Body.String()
	}
	var course int64
	must(t, db.QueryRow(ctx, "SELECT id FROM courses WHERE code='M1'").Scan(&course))
	checkPermission := func(user string, want bool) {
		t.Helper()
		for _, path := range []string{"/api/session", "/api/me"} {
			var view struct {
				Courses []struct {
					ID     int64 `json:"courseId"`
					Manage *bool `json:"canManageAssignments"`
				} `json:"courses"`
			}
			body := expect(user, "GET", path, "", 200)
			must(t, json.Unmarshal([]byte(body), &view))
			if len(view.Courses) != 1 || view.Courses[0].ID != course ||
				view.Courses[0].Manage == nil || *view.Courses[0].Manage != want {
				t.Fatalf("%s %s: expected canManageAssignments=%t, got %s", user, path, want, body)
			}
		}
	}
	checkPermission("T", true)
	checkPermission("A", false)
	checkPermission("H", false)
	list := fmt.Sprintf("/api/courses/%d/assignments", course)
	expect("", "GET", list, "", 401)
	expect("B", "GET", list, "", 403)
	expect("X", "GET", list, "", 403)
	draft := `{"title":"测试草稿","description":"","deadline":"","timezone":"Asia/Shanghai","format":{"allowedExtensions":["pdf"],"maxSizeBytes":1024},"criteria":[]}`
	for _, u := range []string{"A", "H", "X"} {
		expect(u, "POST", list, draft, 403)
	}
	expect("T", "POST", list, `{"title":"缺少结构"}`, 400)
	foreign := httptest.NewRequest("POST", list, strings.NewReader(draft))
	foreign.AddCookie(&http.Cookie{Name: "SESSION", Value: tokens["T"]})
	foreign.Header.Set("Origin", "https://other.example.invalid")
	foreign.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, foreign)
	if response.Code != 403 {
		t.Fatal("cross-origin draft accepted")
	}
	var a assignment.Assignment
	must(t, json.Unmarshal([]byte(expect("T", "POST", list, draft, 201)), &a))
	item := fmt.Sprintf("/api/assignments/%d", a.ID)
	publish, history := item+"/publish", item+"/revisions"
	for _, u := range []string{"A", "H", "X"} {
		expect(u, "GET", item, "", 404)
		expect(u, "POST", publish, "", 403)
		expect(u, "PUT", item, draft, 403)
	}
	if strings.Contains(expect("A", "GET", list, "", 200), "测试草稿") || !strings.Contains(expect("T", "GET", list, "", 200), "测试草稿") {
		t.Fatal("incorrect draft visibility")
	}
	if !strings.Contains(expect("T", "POST", publish, "", 400, "1"), "criteria") {
		t.Fatal("missing invalid fields")
	}
	if !strings.Contains(expect("T", "GET", item, "", 200), "测试草稿") {
		t.Fatal("failed publish lost draft")
	}
	full := fmt.Sprintf(`{"title":"测试首版","description":"保留正文","deadline":"%s","timezone":"Asia/Shanghai","format":{"allowedExtensions":["pdf","txt"],"maxSizeBytes":2048},"criteria":[{"name":"完整性","description":"章节齐全"}]}`, time.Now().Add(48*time.Hour).UTC().Format(time.RFC3339))
	expectFormatError := func(path, method, body string, version ...string) {
		t.Helper()
		got := expect("T", method, path, body, 400, version...)
		if !strings.Contains(got, `"VALIDATION_FAILED"`) || !strings.Contains(got, `"format.allowedExtensions"`) {
			t.Fatalf("expected format validation error, got %s", got)
		}
	}
	unsupported := strings.Replace(full, `"txt"`, `"docx"`, 1)
	expectFormatError(list, "POST", unsupported)
	expectFormatError(item, "PUT", unsupported, "1")
	// 旧草稿可能带有之前允许的 DOCX，不能据此创建 V1 或问答区。
	var legacyDraft assignment.Assignment
	emptyFormat := strings.Replace(full, `["pdf","txt"]`, `[]`, 1)
	must(t, json.Unmarshal([]byte(expect("T", "POST", list, emptyFormat, 201)), &legacyDraft))
	draftPath := fmt.Sprintf("/api/assignments/%d", legacyDraft.ID)
	expectFormatError(draftPath+"/publish", "POST", "", "1")
	unsupportedFormats := []string{`["docx"]`, `["pdf","docx"]`}
	for _, formats := range unsupportedFormats {
		_, err = db.Exec(ctx, `UPDATE assignments SET draft_content=jsonb_set(draft_content,
 '{format,allowedExtensions}', $2::jsonb) WHERE id=$1`, legacyDraft.ID, formats)
		must(t, err)
		expectFormatError(draftPath+"/publish", "POST", "", "1")
	}
	expect("A", "GET", draftPath, "", 404)
	check(t, db, fmt.Sprintf(`SELECT NOT EXISTS (SELECT FROM assignment_requirement_versions WHERE assignment_id=%[1]d)
 AND NOT EXISTS (SELECT FROM assignment_qa_spaces WHERE assignment_id=%[1]d)`, legacyDraft.ID))
	// 单选发布和更正均可用，双选由下方带回执的 V1 覆盖。
	var single assignment.Assignment
	pdfOnly := strings.NewReplacer("测试首版", "单选格式", `["pdf","txt"]`, `["pdf"]`).Replace(full)
	must(t, json.Unmarshal([]byte(expect("T", "POST", list, pdfOnly, 201)), &single))
	singlePath := fmt.Sprintf("/api/assignments/%d", single.ID)
	must(t, json.Unmarshal([]byte(expect("T", "POST", singlePath+"/publish", "", 200, "1")), &single))
	if single.VersionNo != 1 || strings.Join(single.Format.Extensions, ",") != "pdf" {
		t.Fatalf("expected PDF-only V1, got %+v", single)
	}
	txtOnly := `{"baseVersion":1,"summary":"改为文本","format":{"allowedExtensions":["txt"],"maxSizeBytes":2048}}`
	must(t, json.Unmarshal([]byte(expect("T", "POST", singlePath+"/revisions", txtOnly, 200)), &single))
	if single.VersionNo != 2 || strings.Join(single.Format.Extensions, ",") != "txt" {
		t.Fatalf("expected TXT-only V2, got %+v", single)
	}
	var expired assignment.Requirements
	must(t, json.Unmarshal([]byte(full), &expired))
	expired.Deadline = time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	body, err := json.Marshal(expired)
	must(t, err)
	expect("T", "PUT", item, string(body), 200, "1")
	if !strings.Contains(expect("T", "POST", publish, "", 400, "2"), "DEADLINE_INVALID") {
		t.Fatal("past deadline accepted")
	}
	expect("A", "GET", item, "", 404)
	expect("T", "PUT", item, full, 200, "2")
	t.Run("stale-draft", func(t *testing.T) {
		// Two tabs saw the same complete draft. Only the second tab saved its changes.
		var other assignment.Assignment
		must(t, json.Unmarshal(send("T", "POST", list, full).Body.Bytes(), &other))
		if other.DraftVersion != 1 || other.VersionNo != 0 || other.PublishedAt != nil {
			t.Fatalf("wrong initial draft metadata: %+v", other)
		}
		path := fmt.Sprintf("/api/assignments/%d", other.ID)
		// A draft stored before the new counter was introduced must also be editable.
		_, err := db.Exec(ctx, "UPDATE assignments SET draft_content=draft_content-'draftVersion' WHERE id=$1", other.ID)
		must(t, err)
		var legacy assignment.Assignment
		must(t, json.Unmarshal(send("T", "GET", path, "").Body.Bytes(), &legacy))
		if legacy.DraftVersion != 1 {
			t.Fatal("legacy draft did not get an initial version")
		}
		edited := strings.Replace(full, "测试首版", "另一个窗口的内容", 1)
		saved := send("T", "PUT", path, edited, "1")
		if saved.Code != 200 {
			t.Fatalf("saving second tab: %d %s", saved.Code, saved.Body)
		}
		for _, op := range []struct{ method, path, body string }{
			{"POST", path + "/publish", ""}, {"PUT", path, full},
		} {
			stale := send("T", op.method, op.path, op.body, "1")
			if stale.Code != 409 || !strings.Contains(stale.Body.String(), "DRAFT_CONFLICT") {
				t.Errorf("stale %s: got %d, want 409 DRAFT_CONFLICT", op.path, stale.Code)
			}
			if got := send("T", op.method, op.path, op.body).Code; got != 400 {
				t.Errorf("%s missing draft version: got %d, want 400", op.path, got)
			}
			for _, token := range []string{"0", "bad"} {
				if got := send("T", op.method, op.path, op.body, token).Code; got != 400 {
					t.Errorf("%s invalid draft version %q: got %d, want 400", op.path, token, got)
				}
			}
		}
		if send("A", "GET", path, "").Code != 404 {
			t.Fatal("student saw a draft after a rejected publish")
		}
		check(t, db, fmt.Sprintf(`SELECT NOT EXISTS (SELECT FROM assignment_requirement_versions WHERE assignment_id=%[1]d)
 AND NOT EXISTS (SELECT FROM assignment_qa_spaces WHERE assignment_id=%[1]d)`, other.ID))
		reloaded := send("T", "GET", path, "")
		var latest assignment.Assignment
		must(t, json.Unmarshal(reloaded.Body.Bytes(), &latest))
		if latest.Title != "另一个窗口的内容" || latest.DraftVersion != 2 {
			t.Fatalf("lost saved draft: %s", reloaded.Body)
		}
		confirmed := send("T", "POST", path+"/publish", "", "2")
		if confirmed.Code != 200 || !strings.Contains(confirmed.Body.String(), "另一个窗口的内容") {
			t.Fatalf("publishing reviewed draft: %d %s", confirmed.Code, confirmed.Body)
		}
		t.Log("stale save and publish rejected; student blocked until confirmed publication")
	})
	t.Run("concurrent-draft-saves", func(t *testing.T) {
		var initial assignment.Assignment
		must(t, json.Unmarshal(send("T", "POST", list, full).Body.Bytes(), &initial))
		path := fmt.Sprintf("/api/assignments/%d", initial.ID)
		start := make(chan struct{})
		status := make(chan int, 2)
		for _, title := range []string{"窗口一", "窗口二"} {
			go func() {
				<-start
				status <- send("T", "PUT", path, strings.Replace(full, "测试首版", title, 1), "1").Code
			}()
		}
		close(start)
		one, two := <-status, <-status
		if !(one == 200 && two == 409 || one == 409 && two == 200) {
			t.Fatalf("concurrent draft saves: %d %d", one, two)
		}
		t.Logf("concurrent draft saves: HTTP %d/%d", one, two)
	})
	// Force a failure after the current pointer has been switched. The whole publish must roll back.
	_, err = db.Exec(ctx, "INSERT INTO assignment_qa_spaces(assignment_id) VALUES ($1)", a.ID)
	must(t, err)
	expect("T", "POST", publish, "", 500, "3")
	expect("A", "GET", item, "", 404)
	_, err = db.Exec(ctx, "DELETE FROM assignment_qa_spaces WHERE assignment_id=$1", a.ID)
	must(t, err)
	must(t, json.Unmarshal([]byte(expect("T", "POST", publish, "", 200, "3")), &a))
	if a.VersionNo != 1 || a.VersionID == nil || a.QA == nil || !a.QA.Open || a.Criteria[0].ID == 0 {
		t.Fatalf("wrong V1 %+v", a)
	}
	check(t, db, fmt.Sprintf("SELECT count(*)=1 FROM assignment_qa_staff WHERE assignment_id=%d AND member_id=%d", a.ID, *a.Publisher))
	expect("T", "PUT", item, draft, 409)
	expect("T", "POST", publish, "", 409)
	expect("X", "GET", item, "", 404)
	expect("X", "GET", history, "", 404)
	expect("A", "GET", history, "", 403)
	expect("A", "GET", item, "", 200)
	if !strings.Contains(expect("A", "GET", list, "", 200), "测试首版") {
		t.Fatal("published title missing")
	}
	// A receipt issued under V1 must keep its original requirement foreign key.
	_, err = db.Exec(ctx, `WITH f AS (INSERT INTO stored_files VALUES ('file134',10,'text/plain','test') RETURNING *),
 s AS (INSERT INTO submission_records(course_id,assignment_id,author_member_id)
 SELECT $1,$2,m.id FROM course_members m JOIN accounts u ON u.id=m.account_id WHERE m.course_id=$1 AND u.login='A' RETURNING id),
 w AS (INSERT INTO work_versions(assignment_id,submission_record_id,requirement_version_id,version_no,submitted_at,file_name,file_format,file_size,storage_key,request_key)
 SELECT $2,s.id,$3,1,now(),'test.txt','txt',f.file_size,f.storage_key,'req134' FROM s,f RETURNING id)
 INSERT INTO submission_receipts(work_version_id) SELECT id FROM w`, course, a.ID, *a.VersionID)
	must(t, err)
	_, err = db.Exec(ctx, `UPDATE submission_records r SET current_version_id=w.id FROM work_versions w WHERE w.submission_record_id=r.id`)
	must(t, err)
	change := fmt.Sprintf(`{"baseVersion":1,"summary":"更正标题、期限与格式","title":"测试新版","deadline":"%s","format":{"allowedExtensions":["pdf"],"maxSizeBytes":4096}}`, time.Now().Add(72*time.Hour).UTC().Format(time.RFC3339))
	for _, u := range []string{"A", "H", "X"} {
		expect(u, "POST", history, change, 403)
	}
	expect("T", "POST", history, `{"baseVersion":1,"summary":" " }`, 400)
	expect("T", "POST", history, `{"baseVersion":1,"summary":"无效","criteria":[]}`, 400)
	for _, formats := range unsupportedFormats {
		expectFormatError(history, "POST", strings.Replace(change, `["pdf"]`, formats, 1))
	}
	check(t, db, fmt.Sprintf(`SELECT current_requirement_version_id=%d AND
 (SELECT count(*) FROM assignment_requirement_versions WHERE assignment_id=a.id)=1
 FROM assignments a WHERE id=%d`, *a.VersionID, a.ID))
	statuses := make(chan int, 2)
	start := make(chan struct{})
	for range 2 {
		go func() { <-start; statuses <- send("T", "POST", history, change).Code }()
	}
	close(start)
	first, second := <-statuses, <-statuses
	if !(first == 200 && second == 409 || first == 409 && second == 200) {
		t.Fatalf("concurrent revision: %d %d", first, second)
	}
	if !strings.Contains(expect("T", "POST", history, change, 409), `"currentVersionNo":2`) {
		t.Fatal("conflict lacks current version")
	}
	var updated assignment.Assignment
	must(t, json.Unmarshal([]byte(expect("A", "GET", item, "", 200)), &updated))
	if updated.Title != "测试新版" || updated.VersionNo != 2 || updated.Description != "保留正文" ||
		updated.Criteria[0].ID == a.Criteria[0].ID || updated.Deadline == a.Deadline ||
		updated.Format.MaxBytes != 4096 || strings.Join(updated.Format.Extensions, ",") != "pdf" {
		t.Fatalf("invalid V2 %+v", updated)
	}
	var historyList []assignment.Version
	must(t, json.Unmarshal([]byte(expect("T", "GET", history, "", 200)), &historyList))
	if len(historyList) != 2 || historyList[0].Number != 2 || historyList[1].Title != "测试首版" ||
		strings.Join(historyList[1].Format.Extensions, ",") != "pdf,txt" {
		t.Fatal("incorrect history")
	}
	if a.PublishedAt == nil || updated.PublishedAt == nil || !a.PublishedAt.Equal(a.UpdatedAt) ||
		!updated.PublishedAt.Equal(historyList[1].PublishedAt) || !updated.PublishedAt.Equal(*a.PublishedAt) ||
		!updated.UpdatedAt.Equal(historyList[0].PublishedAt) || !updated.UpdatedAt.After(*updated.PublishedAt) {
		t.Errorf("first publication %v, V2 publishedAt %v, updatedAt %v", a.PublishedAt, updated.PublishedAt, updated.UpdatedAt)
	}
	t.Logf("V1 publishedAt %v; V2 publishedAt %v, updatedAt %v", a.PublishedAt, updated.PublishedAt, updated.UpdatedAt)
	check(t, db, fmt.Sprintf(`SELECT w.requirement_version_id=%d AND r.current_version_id=w.id FROM submission_receipts p
 JOIN work_versions w ON p.work_version_id=w.id JOIN submission_records r ON w.submission_record_id=r.id WHERE w.assignment_id=%d`, *a.VersionID, a.ID))
	// 独立测试库模拟 M2 轮次引用，项目的 M1 迁移不创建此表。
	_, err = db.Exec(ctx, `CREATE TABLE review_rounds (assignment_id bigint, requirement_version_id bigint)`)
	must(t, err)
	_, err = db.Exec(ctx, `INSERT INTO review_rounds VALUES ($1,$2)`, a.ID, *a.VersionID)
	must(t, err)
	locked := `{"baseVersion":2,"summary":"修改维度","criteria":[{"name":"新维度","description":"新说明"}]}`
	if !strings.Contains(expect("T", "POST", history, locked, 409), "CRITERION_LOCKED") {
		t.Fatal("referenced criteria must remain frozen")
	}
	_, err = db.Exec(ctx, `UPDATE assignment_requirement_versions SET deadline=now()-interval '1 second' WHERE id=$1`, *updated.VersionID)
	must(t, err)
	expect("A", "GET", item, "", 200)
	if !strings.Contains(expect("T", "POST", history, `{"baseVersion":2,"summary":"已截止","title":"不可写"}`, 409), "DEADLINE_PASSED") {
		t.Fatal("expired assignment was reopened")
	}
	_, err = db.Exec(ctx, `UPDATE course_members SET can_manage_assignments=false WHERE id=$1`, *a.Publisher)
	must(t, err)
	checkPermission("T", false)
	expect("T", "GET", item, "", 200)
	if !strings.Contains(expect("T", "GET", history, "", 200), `"versionNo":1`) {
		t.Fatal("teacher without management permission lost history")
	}
	var visible []assignment.Summary
	must(t, json.Unmarshal([]byte(expect("T", "GET", list, "", 200)), &visible))
	for _, row := range visible {
		if row.VersionNo == 0 {
			t.Fatal("teacher without management permission saw a draft")
		}
	}
	expect("T", "GET", draftPath, "", 404)
	expect("T", "POST", list, full, 403)
	expect("T", "PUT", draftPath, full, 403, "1")
	expect("T", "POST", draftPath+"/publish", "", 403, "1")
	expect("T", "POST", history, change, 403)
	_, err = db.Exec(ctx, `UPDATE course_members SET active=false WHERE account_id=(SELECT id FROM accounts WHERE login='A')`)
	must(t, err)
	expect("A", "GET", item, "", 404)
	t.Logf("assignment %d: concurrent HTTP %d/%d, current V2, original receipt still references V1", a.ID, first, second)
}
