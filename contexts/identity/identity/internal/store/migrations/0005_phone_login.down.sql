DROP INDEX users_email_uidx;
DROP INDEX users_phone_uidx;
ALTER TABLE users
    DROP COLUMN display_name,
    DROP COLUMN phone,
    ADD COLUMN username TEXT;
UPDATE users SET username = id;
ALTER TABLE users
    ALTER COLUMN username SET NOT NULL,
    ADD CONSTRAINT users_username_key UNIQUE (username);
