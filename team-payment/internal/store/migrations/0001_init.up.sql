CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TABLE payment_transactions (
    id                 VARCHAR(64) PRIMARY KEY,
    order_id           VARCHAR(64) NOT NULL,
    buyer_id           VARCHAR(64) NOT NULL,
    amount             BIGINT NOT NULL,
    currency           VARCHAR(8) NOT NULL DEFAULT 'VND',
    method             INT NOT NULL DEFAULT 1,
    status             INT NOT NULL DEFAULT 1,
    provider_reference VARCHAR(128) NOT NULL DEFAULT '',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    refunded_amount    BIGINT NOT NULL DEFAULT 0,
    CONSTRAINT payment_transactions_refunded_amount_chk CHECK (
        refunded_amount >= 0 AND refunded_amount <= amount
    ),
    CONSTRAINT payment_transactions_partially_refunded_chk CHECK (
        status <> 5 OR (refunded_amount > 0 AND refunded_amount < amount)
    )
);

ALTER TABLE payment_transactions ADD CONSTRAINT payment_transactions_refunded_full_chk CHECK (
    status <> 4 OR refunded_amount = amount
) NOT VALID;

CREATE INDEX idx_payment_order_id ON payment_transactions (order_id);
CREATE INDEX idx_payment_buyer_id ON payment_transactions (buyer_id);
CREATE UNIQUE INDEX payment_transactions_open_order_uidx ON payment_transactions (order_id) WHERE status <> 6;

CREATE TABLE payment_refunds (
    id               VARCHAR(96) PRIMARY KEY,
    payment_id       VARCHAR(64) NOT NULL REFERENCES payment_transactions (id),
    source           VARCHAR(16) NOT NULL
                     CHECK (source IN ('SELLER_OR_ADMIN', 'RETURN', 'ORDER_CANCEL', 'LEGACY')),
    source_id        VARCHAR(64) NOT NULL,
    requested_amount BIGINT NOT NULL CHECK (requested_amount > 0),
    amount           BIGINT NOT NULL,
    reason           TEXT NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT payment_refunds_applied_chk CHECK (amount >= 0 AND amount <= requested_amount),
    CONSTRAINT payment_refunds_zero_only_return_chk CHECK (amount > 0 OR source = 'RETURN')
);

CREATE INDEX idx_payment_refunds_payment_created ON payment_refunds (payment_id, created_at, id);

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

CREATE TABLE payout_requests (
    id                VARCHAR(64) PRIMARY KEY,
    seller_id         VARCHAR(64) NOT NULL,
    amount            BIGINT NOT NULL,
    bank_code         VARCHAR(32) NOT NULL,
    account_number    VARCHAR(64) NOT NULL,
    account_name      VARCHAR(128) NOT NULL,
    status            INT NOT NULL DEFAULT 1,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    ledger_entry_id   VARCHAR(64),
    idempotency_key   VARCHAR(64),
    resolution_reason VARCHAR(200),
    resolved_by       VARCHAR(64),
    resolved_at       TIMESTAMPTZ
);

CREATE INDEX idx_payout_requests_seller_id ON payout_requests (seller_id);
CREATE INDEX idx_payout_requests_ledger_entry_id ON payout_requests (ledger_entry_id);
CREATE UNIQUE INDEX uq_payout_requests_seller_key ON payout_requests (seller_id, idempotency_key);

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
    )
);

ALTER TABLE wallet_ledger ADD CONSTRAINT wallet_ledger_reference_required_chk CHECK (
    type NOT IN ('ORDER_SETTLEMENT', 'REFUND_DEDUCTION', 'SUBSCRIPTION_FEE', 'COMMISSION', 'COMMISSION_REVERSAL', 'PLATFORM_VOUCHER_CLAWBACK')
    OR reference_id IS NOT NULL
) NOT VALID;

CREATE INDEX idx_wallet_ledger_seller_id ON wallet_ledger (seller_id);
CREATE INDEX idx_wallet_ledger_seller_created ON wallet_ledger (seller_id, created_at DESC, id DESC);
CREATE UNIQUE INDEX uq_wallet_ledger_type_reference ON wallet_ledger (type, reference_id) WHERE reference_id IS NOT NULL;

CREATE TABLE payment_outbox_events (
    event_id       TEXT PRIMARY KEY,
    aggregate_type TEXT NOT NULL,
    aggregate_id   TEXT NOT NULL,
    event_type     TEXT NOT NULL,
    payload        BYTEA NOT NULL,
    request_id     TEXT NOT NULL DEFAULT '',
    status         TEXT NOT NULL DEFAULT 'pending',
    attempts       INT NOT NULL DEFAULT 0,
    available_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_until   TIMESTAMPTZ,
    published_at   TIMESTAMPTZ,
    error          TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    topic          TEXT,
    traceparent    TEXT,
    seq            BIGSERIAL
);

CREATE INDEX payment_outbox_events_status_idx ON payment_outbox_events (status);
CREATE INDEX payment_outbox_events_agg_idx ON payment_outbox_events (aggregate_type, aggregate_id, seq) WHERE status <> 'published';
CREATE INDEX payment_outbox_events_pending_idx ON payment_outbox_events (seq) WHERE status = 'pending';
