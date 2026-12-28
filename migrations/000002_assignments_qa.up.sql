CREATE TABLE assignments (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    course_id bigint NOT NULL REFERENCES courses,
    allow_replacement boolean NOT NULL,
    draft_content jsonb,
    current_requirement_version_id bigint,
    UNIQUE (course_id, id),
    CHECK ((draft_content IS NULL) <> (current_requirement_version_id IS NULL)),
    CHECK (jsonb_typeof(draft_content) = 'object')
);

CREATE TABLE assignment_requirement_versions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    course_id bigint NOT NULL,
    assignment_id bigint NOT NULL,
    version_no integer NOT NULL CHECK (version_no > 0),
    title text NOT NULL CHECK (btrim(title) <> ''),
    description text NOT NULL CHECK (btrim(description) <> ''),
    deadline timestamptz NOT NULL,
    timezone text NOT NULL CHECK (btrim(timezone) <> ''),
    max_size_bytes bigint NOT NULL CHECK (max_size_bytes > 0),
    summary text,
    published_by_member_id bigint NOT NULL,
    published_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((version_no = 1 AND summary IS NULL) OR
           (summary IS NOT NULL AND btrim(summary) <> '')),
    UNIQUE (assignment_id, version_no),
    UNIQUE (assignment_id, id),
    FOREIGN KEY (course_id, assignment_id) REFERENCES assignments (course_id, id),
    FOREIGN KEY (course_id, published_by_member_id) REFERENCES course_members (course_id, id)
);

-- 先插入草稿，再在发布事务中写版本、格式、维度并切换当前引用。
ALTER TABLE assignments ADD CONSTRAINT current_requirement_of_assignment
    FOREIGN KEY (id, current_requirement_version_id)
    REFERENCES assignment_requirement_versions (assignment_id, id);

CREATE TABLE requirement_formats (
    requirement_version_id bigint NOT NULL REFERENCES assignment_requirement_versions,
    extension text NOT NULL CHECK (extension = lower(extension) AND extension ~ '^[^[:space:].][^[:space:]]*$'),
    PRIMARY KEY (requirement_version_id, extension)
);

CREATE TABLE evaluation_criteria (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    requirement_version_id bigint NOT NULL REFERENCES assignment_requirement_versions,
    sort_no integer NOT NULL CHECK (sort_no > 0),
    name text NOT NULL CHECK (btrim(name) <> ''),
    description text NOT NULL CHECK (btrim(description) <> ''),
    UNIQUE (requirement_version_id, sort_no)
);

CREATE TABLE assignment_qa_spaces (
    assignment_id bigint PRIMARY KEY REFERENCES assignments,
    open boolean NOT NULL DEFAULT true,
    closes_at timestamptz
);

-- 答疑授权只有这一处写入来源。撤权不删除已发布的答复。
CREATE TABLE assignment_qa_staff (
    course_id bigint NOT NULL,
    assignment_id bigint NOT NULL REFERENCES assignment_qa_spaces,
    member_id bigint NOT NULL,
    PRIMARY KEY (assignment_id, member_id),
    FOREIGN KEY (course_id, assignment_id) REFERENCES assignments (course_id, id),
    FOREIGN KEY (course_id, member_id) REFERENCES course_members (course_id, id)
);

CREATE TABLE assignment_questions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    course_id bigint NOT NULL,
    assignment_id bigint NOT NULL REFERENCES assignment_qa_spaces,
    asker_member_id bigint NOT NULL,
    content text NOT NULL CHECK (btrim(content) <> ''),
    identity_mode text NOT NULL CHECK (identity_mode IN ('real', 'anonymous')),
    scope text NOT NULL DEFAULT 'asker_teachers' CHECK (scope IN ('asker_teachers', 'class')),
    asked_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (course_id, id),
    FOREIGN KEY (course_id, assignment_id) REFERENCES assignments (course_id, id),
    FOREIGN KEY (course_id, asker_member_id) REFERENCES course_members (course_id, id)
);
CREATE INDEX questions_by_assignment ON assignment_questions (assignment_id, id);

CREATE TABLE assignment_answers (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    course_id bigint NOT NULL,
    question_id bigint NOT NULL,
    version_no integer NOT NULL CHECK (version_no > 0),
    published_by_member_id bigint NOT NULL,
    content text NOT NULL CHECK (btrim(content) <> ''),
    unified boolean NOT NULL,
    scope text NOT NULL,
    is_current_answer boolean NOT NULL,
    published_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((unified AND scope IN ('class', 'students')) OR (NOT unified AND scope = 'asker_teachers')),
    UNIQUE (question_id, version_no),
    UNIQUE (course_id, id),
    FOREIGN KEY (course_id, question_id) REFERENCES assignment_questions (course_id, id),
    FOREIGN KEY (course_id, published_by_member_id) REFERENCES course_members (course_id, id)
);
CREATE UNIQUE INDEX one_current_answer ON assignment_answers (question_id) WHERE is_current_answer;

CREATE TABLE answer_visibility_members (
    course_id bigint NOT NULL,
    answer_id bigint NOT NULL,
    member_id bigint NOT NULL,
    PRIMARY KEY (answer_id, member_id),
    FOREIGN KEY (course_id, answer_id) REFERENCES assignment_answers (course_id, id),
    FOREIGN KEY (course_id, member_id) REFERENCES course_members (course_id, id)
);
