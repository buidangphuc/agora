CREATE TABLE loyalty_accounts (
    user_id      TEXT   PRIMARY KEY,
    coin_balance BIGINT NOT NULL DEFAULT 0,
    streak       INT    NOT NULL DEFAULT 0,
    last_checkin DATE
);

CREATE TABLE checkins (
    user_id    TEXT        NOT NULL,
    day        DATE        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, day)
);
CREATE INDEX checkins_user_idx ON checkins (user_id);
