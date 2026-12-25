ALTER TABLE order_returns
    ADD COLUMN cash_part BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN xu_part BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN voucher_part BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN valued_at TIMESTAMPTZ,
    ADD COLUMN xu_return_owed BOOLEAN NOT NULL DEFAULT false,
    ADD CONSTRAINT order_returns_parts_check CHECK (
        cash_part >= 0 AND xu_part >= 0 AND voucher_part >= 0
        AND (valued_at IS NULL OR cash_part + xu_part = refund_amount)
    ),
    ADD CONSTRAINT order_returns_valued_status_check CHECK (valued_at IS NULL OR status IN (2, 5));

CREATE INDEX order_returns_unvalued_approved_idx ON order_returns (status_changed_at) WHERE status = 2 AND valued_at IS NULL;
CREATE INDEX order_returns_xu_return_owed_idx ON order_returns (id) WHERE xu_return_owed;
