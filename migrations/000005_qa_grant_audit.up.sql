CREATE TABLE assignment_qa_grant_audit (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    course_id bigint NOT NULL,
    assignment_id bigint NOT NULL,
    teacher_member_id bigint NOT NULL,
    ta_member_id bigint NOT NULL,
    granted boolean NOT NULL,
    changed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (course_id, assignment_id) REFERENCES assignments (course_id, id),
    FOREIGN KEY (course_id, teacher_member_id) REFERENCES course_members (course_id, id),
    FOREIGN KEY (course_id, ta_member_id) REFERENCES course_members (course_id, id)
);

CREATE INDEX qa_grant_audit_by_assignment ON assignment_qa_grant_audit (assignment_id, id);
