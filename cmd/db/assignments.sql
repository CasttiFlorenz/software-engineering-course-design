-- 仅供 seed-test 的首次事务使用。通过实际生成的 ID 关联，避免依赖序列起点。
DO $$
DECLARE
    class_id bigint := (SELECT id FROM courses WHERE code = 'M1');
    teacher bigint := (SELECT m.id FROM course_members m JOIN accounts a ON a.id = m.account_id
                       WHERE m.course_id = class_id AND a.login = 'T');
    task_id bigint;
    revision_id bigint;
    task_title text;
BEGIN
    FOREACH task_title IN ARRAY ARRAY['作业甲', '作业乙'] LOOP
        INSERT INTO assignments (course_id, allow_replacement, draft_content)
        VALUES (class_id, true, '{}') RETURNING id INTO task_id;

        INSERT INTO assignment_requirement_versions
            (course_id, assignment_id, version_no, title, description, deadline, timezone,
             max_size_bytes, published_by_member_id)
        VALUES (class_id, task_id, 1, task_title, '提交一份 PDF 报告', now() + interval '7 days',
                'Asia/Shanghai', 10485760, teacher)
        RETURNING id INTO revision_id;
        INSERT INTO requirement_formats VALUES (revision_id, 'pdf');
        INSERT INTO evaluation_criteria (requirement_version_id, sort_no, name, description)
        VALUES (revision_id, 1, '完整性', '报告包含问题、分析过程和结论');
        UPDATE assignments SET draft_content = NULL, current_requirement_version_id = revision_id
        WHERE id = task_id;

        INSERT INTO assignment_qa_spaces (assignment_id) VALUES (task_id);
        INSERT INTO assignment_qa_staff (course_id, assignment_id, member_id)
        SELECT class_id, task_id, m.id FROM course_members m JOIN accounts a ON a.id = m.account_id
        WHERE m.course_id = class_id AND (a.login = 'T' OR (a.login = 'H' AND task_title = '作业甲'));
    END LOOP;
END $$;
