CREATE TABLE voucher_saves (
    user_id    TEXT NOT NULL,
    voucher_id TEXT NOT NULL REFERENCES vouchers (id) ON DELETE CASCADE,
    saved_at   TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_id, voucher_id)
);

CREATE INDEX voucher_saves_voucher_idx ON voucher_saves (voucher_id);
