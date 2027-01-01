package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/access"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/httpapi"
	"github.com/CasttiFlorenz/software-engineering-course-design/internal/identity"
	"github.com/jackc/pgx/v5"
)

func testGrantManagement(t *testing.T, db *pgx.Conn) {
	ctx := t.Context()
	must(t, execute(ctx, db, "migrate"))
	for _, row := range testRoster {
		t.Setenv("YANGAI_TEST_PASSWORD_"+row.login, rand.Text())
	}
	must(t, execute(ctx, db, "seed-test"))
	_, err := db.Exec(ctx, `UPDATE accounts SET must_change=false, activation_state='active',
        email=lower(login)||'@example.invalid', email_verified_at=now() WHERE login IN ('T','H','A')`)
	must(t, err)

	sessions := identity.New(db)
	teacher, _, err := sessions.Login(ctx, "T", os.Getenv("YANGAI_TEST_PASSWORD_T"), "")
	must(t, err)
	assistant, assistantView, err := sessions.Login(ctx, "H", os.Getenv("YANGAI_TEST_PASSWORD_H"), "")
	must(t, err)
	student, _, err := sessions.Login(ctx, "A", os.Getenv("YANGAI_TEST_PASSWORD_A"), "")
	must(t, err)
	handler := httpapi.NewHandler(func(context.Context) error { return nil }, sessions, httpapi.WithGrants(access.NewGrants(db)))

	var courseID, outsideCourseID, memberID, outsideMemberID, assignmentA, assignmentB int64
	must(t, db.QueryRow(ctx, `SELECT c.id FROM courses c WHERE c.code='M1'`).Scan(&courseID))
	must(t, db.QueryRow(ctx, `SELECT c.id FROM courses c WHERE c.code='M1-X'`).Scan(&outsideCourseID))
	must(t, db.QueryRow(ctx, `SELECT id FROM course_members WHERE account_id=$1 AND course_id=$2`,
		assistantView.AccountID, courseID).Scan(&memberID))
	must(t, db.QueryRow(ctx, `SELECT id FROM course_members WHERE course_id=$1`, outsideCourseID).Scan(&outsideMemberID))
	must(t, db.QueryRow(ctx, `SELECT assignment_id FROM assignment_requirement_versions WHERE course_id=$1 AND title='作业甲'`, courseID).Scan(&assignmentA))
	must(t, db.QueryRow(ctx, `SELECT assignment_id FROM assignment_requirement_versions WHERE course_id=$1 AND title='作业乙'`, courseID).Scan(&assignmentB))

	send := func(method string, course int64, token, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		path := "/api/courses/" + strconv.FormatInt(course, 10) + "/qa-grants"
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if token != "" {
			r.AddCookie(&http.Cookie{Name: "SESSION", Value: token})
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Fatalf("%s %s returned %d, want %d: %s", method, path, rec.Code, want, rec.Body.String())
		}
		return rec
	}
	write := func(course, assignment, member int64, token string, granted bool, want int) {
		t.Helper()
		body, err := json.Marshal(map[string]any{"assignmentId": assignment, "memberId": member, "granted": granted})
		must(t, err)
		send(http.MethodPut, course, token, string(body), want)
	}
	send(http.MethodGet, courseID, "", "", http.StatusUnauthorized)
	send(http.MethodGet, courseID, assistant, "", http.StatusForbidden)
	send(http.MethodGet, outsideCourseID, teacher, "", http.StatusForbidden)
	write(courseID, assignmentB, memberID, assistant, true, http.StatusForbidden)
	write(courseID, assignmentB, memberID, student, true, http.StatusForbidden)
	write(courseID, assignmentB, outsideMemberID, teacher, true, http.StatusForbidden)
	write(outsideCourseID, assignmentB, memberID, teacher, true, http.StatusForbidden)
	write(courseID, assignmentB, memberID, teacher, true, http.StatusNoContent)
	write(courseID, assignmentB, memberID, teacher, true, http.StatusNoContent)

	questions, err := db.Query(ctx, `INSERT INTO assignment_questions (course_id, assignment_id, asker_member_id, content, identity_mode)
        SELECT w.course_id, w.id, m.id, 'Question for grant test', 'anonymous'
        FROM assignments w JOIN course_members m ON m.course_id=w.course_id
        JOIN accounts a ON a.id=m.account_id WHERE a.login='A'
        RETURNING id, assignment_id`)
	must(t, err)
	type question struct{ ID, AssignmentID int64 }
	rows, err := pgx.CollectRows(questions, pgx.RowToStructByPos[question])
	must(t, err)
	questionIDs := make(map[int64]int64, len(rows))
	for _, row := range rows {
		questionIDs[row.AssignmentID] = row.ID
	}
	checkPermission := func(assignment int64, allowed bool) {
		t.Helper()
		err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			permission, err := access.AuthorizeAnswerWrite(ctx, tx, assistantView.AccountID, questionIDs[assignment])
			if err == nil && (permission.AssignmentID != assignment || permission.MemberID != memberID) {
				t.Fatalf("wrong grant: %+v", permission)
			}
			return err
		})
		if allowed {
			must(t, err)
		} else if !errors.Is(err, access.ErrAnswerForbidden) {
			t.Fatalf("expected revoked permission, got %v", err)
		}
	}
	checkPermission(assignmentA, true)
	write(courseID, assignmentA, memberID, teacher, false, http.StatusNoContent)
	write(courseID, assignmentA, memberID, teacher, false, http.StatusNoContent)
	checkPermission(assignmentA, false)
	checkPermission(assignmentB, true)

	rec := send(http.MethodGet, courseID, teacher, "", http.StatusOK)
	var settings access.GrantSettings
	must(t, json.Unmarshal(rec.Body.Bytes(), &settings))
	if len(settings.Assignments) != 2 || len(settings.Assistants) != 2 {
		t.Fatalf("unexpected settings: %+v", settings)
	}
	var seen bool
	for _, row := range settings.Assistants {
		if row.MemberID == memberID {
			seen = len(row.GrantedAssignmentIDs) == 1 && row.GrantedAssignmentIDs[0] == assignmentB
		}
	}
	if !seen {
		t.Fatalf("refresh did not show the remaining grant: %+v", settings)
	}
	check(t, db, `SELECT array_agg(g.granted ORDER BY g.id)=ARRAY[true,false]
        AND bool_and(t.role='teacher' AND a.login='T' AND g.changed_at IS NOT NULL)
        FROM assignment_qa_grant_audit g JOIN course_members t ON t.id=g.teacher_member_id
        JOIN accounts a ON a.id=t.account_id`)
}
