package main

import (
	"context"
	"errors"
	"testing"

	"github.com/CasttiFlorenz/software-engineering-course-design/internal/access"
	"github.com/jackc/pgx/v5"
)

func testQA(t *testing.T, db *pgx.Conn) {
	_, err := db.Exec(t.Context(), `
        INSERT INTO assignment_questions (course_id,assignment_id,asker_member_id,content,identity_mode)
        SELECT v.course_id,v.assignment_id,m.id,'Question','anonymous'
        FROM assignment_requirement_versions v JOIN course_members m ON m.course_id=v.course_id
        JOIN accounts a ON a.id=m.account_id WHERE a.login='A' AND v.title='作业甲';
        INSERT INTO assignment_answers (course_id,question_id,version_no,published_by_member_id,
            content,unified,scope,is_current_answer)
        SELECT q.course_id,q.id,1,s.member_id,'Answer',true,'students',true
        FROM assignment_questions q JOIN assignment_qa_staff s ON s.assignment_id=q.assignment_id;
        INSERT INTO answer_visibility_members (course_id,answer_id,member_id)
        SELECT a.course_id,a.id,q.asker_member_id FROM assignment_answers a
        JOIN assignment_questions q ON q.id=a.question_id`)
	must(t, err)
	reject(t, db, "23505", `INSERT INTO assignment_answers (course_id,question_id,version_no,published_by_member_id,
        content,unified,scope,is_current_answer)
        SELECT course_id,question_id,2,published_by_member_id,'Second',false,'asker_teachers',true
        FROM assignment_answers`)
	reject(t, db, "23503", `UPDATE answer_visibility_members SET member_id=(
        SELECT m.id FROM course_members m JOIN accounts a ON a.id=m.account_id WHERE a.login='X')`)
	reject(t, db, "23503", `INSERT INTO assignment_qa_staff (course_id,assignment_id,member_id)
        SELECT s.course_id,s.assignment_id,m.id FROM assignment_qa_staff s
        JOIN course_members m ON m.course_id<>s.course_id`)
	check(t, db, "SELECT count(*)=1 FROM assignment_answers WHERE is_current_answer")
	t.Run("revoke-one-assignment", func(t *testing.T) {
		testQARevocationData(t, db)
	})
}

// Exercise the database authorization for IT-02 using the same account before
// and after revocation.
func testQARevocationData(t *testing.T, db *pgx.Conn) {
	ctx := t.Context()
	tx, err := db.Begin(ctx)
	must(t, err)
	defer tx.Rollback(context.Background())

	var accountID, memberID, courseID, assignmentA, assignmentB int64
	must(t, tx.QueryRow(ctx, `UPDATE course_members m SET active=true FROM accounts a
        WHERE a.id=m.account_id AND a.login='H' AND m.role='ta'
        RETURNING a.id, m.id, m.course_id`).Scan(&accountID, &memberID, &courseID))
	for _, assignment := range []struct {
		title string
		id    *int64
	}{{"作业甲", &assignmentA}, {"作业乙", &assignmentB}} {
		must(t, tx.QueryRow(ctx, `SELECT assignment_id FROM assignment_requirement_versions
            WHERE course_id=$1 AND title=$2 AND version_no=1`, courseID, assignment.title).Scan(assignment.id))
	}
	granted, err := tx.Exec(ctx, `INSERT INTO assignment_qa_staff (course_id, assignment_id, member_id)
        VALUES ($1, $2, $4), ($1, $3, $4)`, courseID, assignmentA, assignmentB, memberID)
	must(t, err)
	if granted.RowsAffected() != 2 {
		t.Fatal("expected grants on both assignments")
	}
	var questionA, questionB int64
	must(t, tx.QueryRow(ctx, `SELECT id FROM assignment_questions WHERE assignment_id=$1`, assignmentA).Scan(&questionA))
	must(t, tx.QueryRow(ctx, `INSERT INTO assignment_questions (course_id, assignment_id, asker_member_id, content, identity_mode)
        SELECT course_id, $2, asker_member_id, 'Question on B', 'anonymous'
        FROM assignment_questions WHERE id=$1 RETURNING id`, questionA, assignmentB).Scan(&questionB))
	permission, err := access.AuthorizeAnswerWrite(ctx, tx, accountID, questionA)
	must(t, err)
	if permission.CourseID != courseID || permission.AssignmentID != assignmentA || permission.MemberID != memberID {
		t.Fatalf("wrong permission: %+v", permission)
	}
	var answerID int64
	must(t, tx.QueryRow(ctx, `INSERT INTO assignment_answers
        (course_id, question_id, version_no, published_by_member_id, content, unified, scope, is_current_answer)
        SELECT course_id, id, 2, $2, 'Historical answer from H', false, 'asker_teachers', false
        FROM assignment_questions WHERE assignment_id=$1 RETURNING id`, assignmentA, memberID).Scan(&answerID))

	revoked, err := tx.Exec(ctx, `DELETE FROM assignment_qa_staff
        WHERE course_id=$1 AND assignment_id=$2 AND member_id=$3`, courseID, assignmentA, memberID)
	must(t, err)
	if revoked.RowsAffected() != 1 {
		t.Fatal("expected exactly one grant to be revoked")
	}
	if _, err := access.AuthorizeAnswerWrite(ctx, tx, accountID, questionA); !errors.Is(err, access.ErrAnswerForbidden) {
		t.Fatalf("expected question on A to be forbidden after revocation, got %v", err)
	}
	permission, err = access.AuthorizeAnswerWrite(ctx, tx, accountID, questionB)
	must(t, err)
	if permission.AssignmentID != assignmentB || permission.MemberID != memberID {
		t.Fatalf("wrong permission for B: %+v", permission)
	}
	var hasA, hasB, hasAnswer bool
	must(t, tx.QueryRow(ctx, `SELECT
        EXISTS (SELECT 1 FROM assignment_qa_staff WHERE member_id=$1 AND assignment_id=$2),
        EXISTS (SELECT 1 FROM assignment_qa_staff WHERE member_id=$1 AND assignment_id=$3),
        EXISTS (SELECT 1 FROM assignment_answers WHERE id=$4 AND published_by_member_id=$1)`,
		memberID, assignmentA, assignmentB, answerID).Scan(&hasA, &hasB, &hasAnswer))
	if hasA || !hasB || !hasAnswer {
		t.Fatalf("after revoking A: grant A=%t, grant B=%t, historical answer=%t", hasA, hasB, hasAnswer)
	}
}

// Two assignments, the same student, one successful submission and a later correction.
func testReferences(t *testing.T, db *pgx.Conn) {
	t.Helper()
	ctx := t.Context()
	_, err := db.Exec(ctx, `
        INSERT INTO submission_records (course_id, assignment_id, author_member_id)
        SELECT a.course_id, a.id, m.id FROM assignments a
        JOIN course_members m ON m.course_id=a.course_id JOIN accounts u ON u.id=m.account_id
        WHERE u.login='A';

        INSERT INTO stored_files (storage_key,file_size,media_type,digest)
        VALUES ('sample',12,'application/pdf','fixture-digest'), ('other',12,'application/pdf','other-digest');

        INSERT INTO work_versions (assignment_id,submission_record_id,requirement_version_id,
            version_no,submitted_at,file_name,file_format,file_size,storage_key,request_key)
        SELECT s.assignment_id,s.id,v.id,1,now(),'report.pdf','pdf',12,'sample','first'
        FROM submission_records s JOIN assignment_requirement_versions v ON v.assignment_id=s.assignment_id
        WHERE v.title='作业甲';

        INSERT INTO submission_receipts (work_version_id) SELECT id FROM work_versions;
        UPDATE submission_records s SET current_version_id=w.id,sealed_version_id=w.id
        FROM work_versions w WHERE w.submission_record_id=s.id;

        INSERT INTO assignment_requirement_versions (course_id,assignment_id,version_no,title,description,
            deadline,timezone,max_size_bytes,summary,published_by_member_id)
        SELECT course_id,assignment_id,2,title,description,deadline + interval '1 day',timezone,
            max_size_bytes,'延期',published_by_member_id FROM assignment_requirement_versions WHERE title='作业甲';
        INSERT INTO requirement_formats SELECT id,'pdf' FROM assignment_requirement_versions WHERE version_no=2;
        INSERT INTO evaluation_criteria (requirement_version_id, sort_no, name, description)
        SELECT id,1,'完整性','报告包含问题、分析过程和结论' FROM assignment_requirement_versions WHERE version_no=2;
        UPDATE assignments a SET current_requirement_version_id=v.id FROM assignment_requirement_versions v
        WHERE a.id=v.assignment_id AND v.version_no=2;

        INSERT INTO idempotency_records(account_id,method,resource,request_key,request_digest,response_status,response_body)
        SELECT id,'POST','assignment-a','first','sample',201,'{}' FROM accounts WHERE login IN ('A','B');
    `)
	must(t, err)
	reject(t, db, "23503", `UPDATE assignments SET current_requirement_version_id=(
        SELECT id FROM assignment_requirement_versions WHERE version_no=2)
        WHERE id=(SELECT assignment_id FROM assignment_requirement_versions WHERE title='作业乙')`)
	reject(t, db, "23503", `UPDATE submission_records SET current_version_id=(SELECT id FROM work_versions)
        WHERE current_version_id IS NULL`)
	reject(t, db, "23514", `UPDATE submission_records SET sealed_version_id=(SELECT id FROM work_versions)
        WHERE current_version_id IS NULL`)
	reject(t, db, "23503", `INSERT INTO work_versions (assignment_id,submission_record_id,requirement_version_id,
        version_no,submitted_at,file_name,file_format,file_size,storage_key,request_key)
        SELECT w.assignment_id,w.submission_record_id,v.id,2,now(),'other.pdf','pdf',12,'other','second'
        FROM work_versions w CROSS JOIN assignment_requirement_versions v WHERE v.title='作业乙'`)
	reject(t, db, "23503", `UPDATE submission_records SET author_member_id=(SELECT m.id FROM course_members m
        JOIN accounts u ON u.id=m.account_id WHERE u.login='X')`)
	reject(t, db, "23505", "INSERT INTO submission_receipts(work_version_id) SELECT id FROM work_versions")
	reject(t, db, "23505", "INSERT INTO idempotency_records SELECT * FROM idempotency_records LIMIT 1")
	reject(t, db, "23505", "INSERT INTO accounts(login,name,password_hash) SELECT login,name,password_hash FROM accounts LIMIT 1")
	reject(t, db, "23505", `INSERT INTO course_members(course_id,account_id,role)
        SELECT course_id,account_id,role FROM course_members LIMIT 1`)
	reject(t, db, "23514", "UPDATE assignments SET draft_content='{}'")
	reject(t, db, "23514", "UPDATE assignment_requirement_versions SET summary=NULL WHERE version_no=2")
	check(t, db, "SELECT count(*)=1 FROM submission_receipts")
}
