DROP INDEX verifications_by_group;
ALTER TABLE email_verifications DROP CONSTRAINT email_verifications_group_purpose_key;
-- 旧结构无法表达用途与组，回滚前使所有在途验证失效：
-- 否则重建 (account_id) 唯一索引时会出现重复，且回退不得复活旧验证码。
UPDATE email_verifications SET invalidated_at = now()
    WHERE consumed_at IS NULL AND invalidated_at IS NULL;
DROP INDEX one_pending_verification;
CREATE UNIQUE INDEX one_pending_verification ON email_verifications (account_id)
    WHERE consumed_at IS NULL AND invalidated_at IS NULL;
ALTER TABLE email_verifications DROP CONSTRAINT email_verifications_purpose_valid;
ALTER TABLE email_verifications DROP COLUMN purpose;
ALTER TABLE email_verifications DROP COLUMN group_id;
-- 会话保持已撤销状态，回滚不复活升级前已失效的旧会话。
ALTER TABLE accounts DROP CONSTRAINT accounts_pending_email_unverified;
ALTER TABLE accounts DROP CONSTRAINT accounts_active_requires_verified;
ALTER TABLE accounts DROP CONSTRAINT accounts_activation_state_valid;
ALTER TABLE accounts DROP COLUMN activation_state;
