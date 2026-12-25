DROP INDEX IF EXISTS password_reset_tokens_expires_at_idx;
DROP TABLE IF EXISTS account_mails;
ALTER TABLE users
    DROP CONSTRAINT IF EXISTS users_email_verified_check,
    DROP COLUMN IF EXISTS pending_email,
    DROP COLUMN IF EXISTS email_verified_at,
    DROP COLUMN IF EXISTS email;
