ALTER TABLE users
    ADD COLUMN phone        TEXT,
    ADD COLUMN display_name TEXT,
    DROP COLUMN username;

CREATE UNIQUE INDEX users_phone_uidx ON users (phone);
CREATE UNIQUE INDEX users_email_uidx ON users (lower(email));
