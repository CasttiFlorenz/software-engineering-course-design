-- 激活阶段取代首次改密布尔标记：账号生命周期拆为 must_change、pending_email、active。
ALTER TABLE accounts ADD COLUMN activation_state text NOT NULL DEFAULT 'must_change';
UPDATE accounts SET activation_state = CASE
    WHEN must_change THEN 'must_change'
    WHEN email_verified_at IS NOT NULL THEN 'active'
    ELSE 'pending_email'
END;
ALTER TABLE accounts ADD CONSTRAINT accounts_activation_state_valid
    CHECK (activation_state IN ('must_change', 'pending_email', 'active'));
-- 已激活必须有已验证邮箱，待绑阶段不得保留已验证邮箱。
ALTER TABLE accounts ADD CONSTRAINT accounts_active_requires_verified
    CHECK (activation_state <> 'active' OR email_verified_at IS NOT NULL);
ALTER TABLE accounts ADD CONSTRAINT accounts_pending_email_unverified
    CHECK (activation_state <> 'pending_email' OR email_verified_at IS NULL);

-- 阶段切换后旧令牌不得按旧语义继续使用。
UPDATE sessions SET revoked_at = now() WHERE revoked_at IS NULL;

-- 验证码增加用途与组编号：换绑同组两条，其余每次申请一组。
ALTER TABLE email_verifications ADD COLUMN group_id uuid NOT NULL DEFAULT gen_random_uuid();
ALTER TABLE email_verifications ADD COLUMN purpose text NOT NULL DEFAULT 'activate';
ALTER TABLE email_verifications ADD CONSTRAINT email_verifications_purpose_valid
    CHECK (purpose IN ('activate', 'change_password', 'change_old', 'change_new', 'recover'));
-- 旧请求用途不明，按已失效归档，不复用旧码。
UPDATE email_verifications SET invalidated_at = now()
    WHERE consumed_at IS NULL AND invalidated_at IS NULL;
DROP INDEX one_pending_verification;
CREATE UNIQUE INDEX one_pending_verification ON email_verifications (account_id, purpose)
    WHERE consumed_at IS NULL AND invalidated_at IS NULL;
ALTER TABLE email_verifications ADD CONSTRAINT email_verifications_group_purpose_key
    UNIQUE (group_id, purpose);
CREATE INDEX verifications_by_group ON email_verifications (group_id);
