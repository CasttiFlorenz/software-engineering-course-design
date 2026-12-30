DROP INDEX verifications_by_group;
ALTER TABLE email_verifications DROP CONSTRAINT email_verifications_group_purpose_key;
DROP INDEX one_pending_verification;
CREATE UNIQUE INDEX one_pending_verification ON email_verifications (account_id)
    WHERE consumed_at IS NULL AND invalidated_at IS NULL;
ALTER TABLE email_verifications DROP CONSTRAINT email_verifications_purpose_valid;
ALTER TABLE email_verifications DROP COLUMN purpose;
ALTER TABLE email_verifications DROP COLUMN group_id;
ALTER TABLE accounts DROP CONSTRAINT accounts_pending_email_unverified;
ALTER TABLE accounts DROP CONSTRAINT accounts_active_requires_verified;
ALTER TABLE accounts DROP CONSTRAINT accounts_activation_state_valid;
ALTER TABLE accounts DROP COLUMN activation_state;
