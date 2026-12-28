-- 登录身份全校唯一。课程角色与资格只记录在 course_members 上。
CREATE TABLE accounts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    login text NOT NULL UNIQUE CHECK (login <> '' AND login !~ '^[[:space:]]|[[:space:]]$'),
    name text NOT NULL CHECK (name ~ '[^[:space:]]'),
    password_hash text NOT NULL CHECK (password_hash <> ''),
    active boolean NOT NULL DEFAULT true,
    must_change boolean NOT NULL DEFAULT true,
    email text CHECK (email ~ '[^[:space:]]'),
    email_verified_at timestamptz,
    CONSTRAINT verified_email_pair CHECK ((email IS NULL) = (email_verified_at IS NULL))
);

CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) > 0),
    account_id bigint NOT NULL REFERENCES accounts,
    restricted boolean NOT NULL,
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz
);
CREATE INDEX sessions_by_account ON sessions (account_id);

-- 目标地址在确认前不覆盖原邮箱。发起新请求时先锁账号，再作废此前未完成的请求。
CREATE TABLE email_verifications (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id bigint NOT NULL REFERENCES accounts,
    target_email text NOT NULL CHECK (target_email ~ '[^[:space:]]'),
    code_hash bytea NOT NULL CHECK (octet_length(code_hash) > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    accepted_at timestamptz,
    expires_at timestamptz NOT NULL,
    failed_attempts integer NOT NULL DEFAULT 0 CHECK (failed_attempts >= 0),
    consumed_at timestamptz,
    invalidated_at timestamptz,
    CHECK (expires_at > created_at),
    CHECK (accepted_at >= created_at AND accepted_at < expires_at),
    CHECK (invalidated_at >= created_at),
    CONSTRAINT valid_consumption CHECK (consumed_at IS NULL OR (
        accepted_at IS NOT NULL AND consumed_at >= accepted_at
        AND consumed_at < expires_at AND invalidated_at IS NULL
    ))
);
CREATE UNIQUE INDEX one_pending_verification ON email_verifications (account_id)
    WHERE consumed_at IS NULL AND invalidated_at IS NULL;
CREATE INDEX verifications_by_account ON email_verifications (account_id, created_at DESC);
CREATE INDEX verifications_by_target ON email_verifications (target_email, created_at DESC);

CREATE TABLE courses (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code text NOT NULL UNIQUE CHECK (btrim(code) <> ''),
    name text NOT NULL CHECK (btrim(name) <> '')
);

CREATE TABLE course_members (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    course_id bigint NOT NULL REFERENCES courses,
    account_id bigint NOT NULL REFERENCES accounts,
    role text NOT NULL CHECK (role IN ('teacher', 'ta', 'student')),
    active boolean NOT NULL DEFAULT true,
    can_manage_assignments boolean NOT NULL DEFAULT false,
    UNIQUE (course_id, account_id),
    UNIQUE (course_id, id),
    CHECK (NOT can_manage_assignments OR role = 'teacher')
);
CREATE INDEX memberships_by_account ON course_members (account_id);
