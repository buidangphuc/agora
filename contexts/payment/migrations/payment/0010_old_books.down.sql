CREATE TABLE seller_wallets (
    id         VARCHAR(64) PRIMARY KEY,
    seller_id  VARCHAR(64) NOT NULL UNIQUE,
    balance    BIGINT NOT NULL DEFAULT 0,
    currency   VARCHAR(8) NOT NULL DEFAULT 'VND',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_seller_wallets_seller_id ON seller_wallets (seller_id);

CREATE TABLE wallet_transactions (
    id           VARCHAR(64) PRIMARY KEY,
    wallet_id    VARCHAR(64) NOT NULL,
    amount       BIGINT NOT NULL,
    type         INT NOT NULL,
    reference_id VARCHAR(128) NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_wallet_transactions_wallet_id ON wallet_transactions (wallet_id);
CREATE INDEX idx_wallet_transactions_reference_id ON wallet_transactions (reference_id);

CREATE TABLE payment_refunds (
    id               VARCHAR(96) PRIMARY KEY,
    payment_id       VARCHAR(64) NOT NULL REFERENCES payment_transactions (id),
    source           VARCHAR(16) NOT NULL
                     CHECK (source IN ('SELLER_OR_ADMIN', 'RETURN', 'ORDER_CANCEL', 'LEGACY')),
    source_id        VARCHAR(64) NOT NULL,
    requested_amount BIGINT NOT NULL,
    amount           BIGINT NOT NULL,
    reason           TEXT NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    xu_amount        BIGINT NOT NULL DEFAULT 0,
    CONSTRAINT payment_refunds_requested_amount_check CHECK (
        requested_amount > 0 OR (requested_amount = 0 AND source = 'ORDER_CANCEL')
    ),
    CONSTRAINT payment_refunds_applied_chk CHECK (
        amount >= 0 AND xu_amount >= 0 AND amount + xu_amount <= requested_amount
    ),
    CONSTRAINT payment_refunds_zero_only_return_chk CHECK (
        amount + xu_amount > 0 OR source = 'RETURN' OR (source = 'ORDER_CANCEL' AND requested_amount = 0)
    )
);

CREATE INDEX idx_payment_refunds_payment_created ON payment_refunds (payment_id, created_at, id);

CREATE TABLE cod_share_reversals (
    return_id      VARCHAR(64) PRIMARY KEY,
    order_id       VARCHAR(64) NOT NULL,
    seller_id      VARCHAR(64) NOT NULL,
    xu_amount      BIGINT NOT NULL,
    voucher_amount BIGINT NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT cod_share_reversals_amount_check CHECK (xu_amount >= 0 AND voucher_amount >= 0 AND xu_amount + voucher_amount > 0)
);

CREATE INDEX cod_share_reversals_order_idx ON cod_share_reversals (order_id);

CREATE TABLE wallet_ledger (
    id                  VARCHAR(64) PRIMARY KEY,
    seller_id           VARCHAR(64) NOT NULL,
    type                VARCHAR(48) NOT NULL,
    amount              BIGINT NOT NULL,
    status              VARCHAR(24) NOT NULL DEFAULT 'COMPLETED',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    reference_id        VARCHAR(96),
    commission_rate_bps INTEGER,
    CONSTRAINT wallet_ledger_type_sign_chk CHECK (
        (type = 'ORDER_SETTLEMENT' AND amount > 0)
        OR (type = 'REFUND_DEDUCTION' AND amount < 0)
        OR (type = 'PAYOUT' AND (amount < 0 OR (status = 'REJECTED' AND amount > 0)))
        OR (type = 'SUBSCRIPTION_FEE' AND amount < 0)
        OR (type = 'COMMISSION' AND amount < 0)
        OR (type = 'COMMISSION_REVERSAL' AND amount > 0)
        OR (type = 'PLATFORM_VOUCHER_CLAWBACK' AND amount < 0)
        OR (type = 'XU_CLAWBACK' AND amount < 0)
        OR (type = 'COD_PLATFORM_SHARE' AND amount > 0)
        OR (type = 'COD_SHARE_REVERSAL' AND amount < 0)
    ),
    CONSTRAINT wallet_ledger_status_chk CHECK (status IN ('PENDING', 'COMPLETED', 'REJECTED'))
);

CREATE INDEX idx_wallet_ledger_seller_id ON wallet_ledger (seller_id);
CREATE INDEX idx_wallet_ledger_seller_created ON wallet_ledger (seller_id, created_at DESC, id DESC);
CREATE UNIQUE INDEX uq_wallet_ledger_type_reference ON wallet_ledger (type, reference_id) WHERE reference_id IS NOT NULL;

ALTER TABLE wallet_ledger ADD CONSTRAINT wallet_ledger_reference_required_chk CHECK (
    type NOT IN ('ORDER_SETTLEMENT', 'REFUND_DEDUCTION', 'SUBSCRIPTION_FEE', 'COMMISSION', 'COMMISSION_REVERSAL',
                 'PLATFORM_VOUCHER_CLAWBACK', 'XU_CLAWBACK', 'COD_PLATFORM_SHARE', 'COD_SHARE_REVERSAL')
    OR reference_id IS NOT NULL
) NOT VALID;

ALTER TABLE payment_refunds
    ADD COLUMN undo_goods_paid     BIGINT,
    ADD COLUMN undo_goods_undone   BIGINT,
    ADD COLUMN undo_voucher_undone BIGINT,
    ADD COLUMN undo_all_goods      BOOLEAN,
    ADD COLUMN undo_value_undone   BIGINT,
    ADD CONSTRAINT payment_refunds_undo_chk CHECK (
        num_nonnulls(undo_goods_paid, undo_goods_undone, undo_voucher_undone, undo_all_goods, undo_value_undone) IN (0, 5)
        AND (undo_goods_paid IS NULL OR (undo_goods_undone BETWEEN 0 AND undo_goods_paid AND undo_voucher_undone >= 0 AND undo_value_undone >= 0))
    );
ALTER TABLE payment_refunds
    DROP CONSTRAINT payment_refunds_zero_only_return_chk,
    ADD CONSTRAINT payment_refunds_zero_chk CHECK (
        amount + xu_amount > 0 OR source IN ('RETURN', 'SELLER_OR_ADMIN') OR (source = 'ORDER_CANCEL' AND requested_amount = 0)
    );
ALTER TABLE payment_refunds
    DROP CONSTRAINT payment_refunds_undo_chk,
    DROP COLUMN undo_value_undone,
    ADD CONSTRAINT payment_refunds_undo_chk CHECK (
        num_nonnulls(undo_goods_paid, undo_goods_undone, undo_voucher_undone, undo_all_goods) IN (0, 4)
        AND (undo_goods_paid IS NULL OR (undo_goods_undone BETWEEN 0 AND undo_goods_paid AND undo_voucher_undone >= 0))
    );

ALTER TABLE payout_requests ADD COLUMN ledger_entry_id VARCHAR(64);
CREATE INDEX idx_payout_requests_ledger_entry_id ON payout_requests (ledger_entry_id);
