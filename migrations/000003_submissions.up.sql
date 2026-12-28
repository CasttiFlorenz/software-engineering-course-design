-- 私有卷保存内容。文件名和要求版本是交稿时的快照。
CREATE TABLE stored_files (
    storage_key text PRIMARY KEY CHECK (btrim(storage_key) <> ''),
    file_size bigint NOT NULL CHECK (file_size >= 0),
    media_type text NOT NULL CHECK (btrim(media_type) <> ''),
    digest text NOT NULL CHECK (btrim(digest) <> ''),
    UNIQUE (storage_key, file_size)
);

CREATE TABLE submission_records (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    course_id bigint NOT NULL,
    assignment_id bigint NOT NULL,
    author_member_id bigint NOT NULL,
    current_version_id bigint,
    sealed_version_id bigint,
    UNIQUE (assignment_id, author_member_id),
    UNIQUE (assignment_id, id),
    FOREIGN KEY (course_id, assignment_id) REFERENCES assignments (course_id, id),
    FOREIGN KEY (course_id, author_member_id) REFERENCES course_members (course_id, id),
    CHECK (sealed_version_id IS NULL OR sealed_version_id IS NOT DISTINCT FROM current_version_id)
);

CREATE TABLE work_versions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    assignment_id bigint NOT NULL,
    submission_record_id bigint NOT NULL,
    requirement_version_id bigint NOT NULL,
    status text NOT NULL DEFAULT 'submitted' CHECK (status = 'submitted'),
    version_no integer NOT NULL CHECK (version_no > 0),
    submitted_at timestamptz NOT NULL,
    file_name text NOT NULL CHECK (btrim(file_name) <> ''),
    file_format text NOT NULL,
    file_size bigint NOT NULL,
    storage_key text NOT NULL UNIQUE,
    request_key text NOT NULL CHECK (btrim(request_key) <> ''),
    UNIQUE (submission_record_id, id),
    UNIQUE (submission_record_id, version_no),
    UNIQUE (submission_record_id, request_key),
    FOREIGN KEY (assignment_id, submission_record_id) REFERENCES submission_records (assignment_id, id),
    FOREIGN KEY (assignment_id, requirement_version_id)
        REFERENCES assignment_requirement_versions (assignment_id, id),
    FOREIGN KEY (requirement_version_id, file_format) REFERENCES requirement_formats,
    FOREIGN KEY (storage_key, file_size) REFERENCES stored_files (storage_key, file_size)
);

ALTER TABLE submission_records
    ADD CONSTRAINT current_work_of_submission FOREIGN KEY (id, current_version_id)
        REFERENCES work_versions (submission_record_id, id),
    ADD CONSTRAINT sealed_work_of_submission FOREIGN KEY (id, sealed_version_id)
        REFERENCES work_versions (submission_record_id, id);

CREATE TABLE submission_receipts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    work_version_id bigint NOT NULL UNIQUE REFERENCES work_versions
);

-- 调用方须先鉴权。只保存已成功的业务响应，禁止写入登录及一次性凭据。
CREATE TABLE idempotency_records (
    account_id bigint NOT NULL REFERENCES accounts,
    method text NOT NULL CHECK (btrim(method) <> ''),
    resource text NOT NULL CHECK (btrim(resource) <> ''),
    request_key text NOT NULL CHECK (btrim(request_key) <> ''),
    request_digest text NOT NULL CHECK (btrim(request_digest) <> ''),
    response_status integer NOT NULL CHECK (response_status BETWEEN 200 AND 299),
    response_body jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (account_id, method, resource, request_key)
);
