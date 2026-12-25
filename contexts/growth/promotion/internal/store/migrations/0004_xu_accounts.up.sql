CREATE TABLE xu_accounts (
    user_id      TEXT PRIMARY KEY,
    streak       INT NOT NULL DEFAULT 0,
    last_checkin DATE,
    CONSTRAINT xu_accounts_streak_check CHECK (streak >= 0)
);

CREATE TABLE xu_lots (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES xu_accounts (user_id) ON DELETE CASCADE,
    kind       TEXT NOT NULL,
    source_id  TEXT NOT NULL,
    amount     BIGINT NOT NULL,
    remaining  BIGINT NOT NULL,
    earned_at  TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT xu_lots_source_unique UNIQUE (kind, source_id),
    CONSTRAINT xu_lots_kind_check CHECK (kind IN ('CHECK_IN', 'REFERRAL', 'RETURN')),
    CONSTRAINT xu_lots_amount_check CHECK (amount > 0),
    CONSTRAINT xu_lots_remaining_check CHECK (remaining >= 0 AND remaining <= amount)
);

CREATE INDEX xu_lots_user_idx ON xu_lots (user_id, expires_at, id);
CREATE INDEX xu_lots_open_idx ON xu_lots (expires_at) WHERE remaining > 0;
CREATE INDEX xu_lots_earned_idx ON xu_lots (earned_at);

CREATE TABLE xu_entries (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES xu_accounts (user_id) ON DELETE CASCADE,
    kind       TEXT NOT NULL,
    amount     BIGINT NOT NULL,
    ref        TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT xu_entries_ref_unique UNIQUE (kind, ref),
    CONSTRAINT xu_entries_kind_check CHECK (kind IN ('CHECK_IN', 'REFERRAL', 'SPEND', 'RETURN', 'EXPIRE')),
    CONSTRAINT xu_entries_amount_check CHECK (amount <> 0)
);

CREATE INDEX xu_entries_user_idx ON xu_entries (user_id, created_at DESC, id DESC);
