ALTER TABLE password_reset_tokens
    ADD COLUMN mail_id TEXT UNIQUE;
