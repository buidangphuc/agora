CREATE TABLE provider_receipts (
    provider        VARCHAR(32) NOT NULL,
    provider_txn_id VARCHAR(128) NOT NULL,
    attempt_id      VARCHAR(64) NOT NULL,
    amount          BIGINT NOT NULL CHECK (amount > 0),
    status          VARCHAR(16) NOT NULL DEFAULT 'RECEIVED' CHECK (status IN ('RECEIVED', 'DONE')),
    received_at     TIMESTAMPTZ NOT NULL,
    next_try_at     TIMESTAMPTZ NOT NULL,
    done_at         TIMESTAMPTZ,
    PRIMARY KEY (provider, provider_txn_id)
);

CREATE INDEX provider_receipts_attempt_idx ON provider_receipts (attempt_id);
CREATE INDEX provider_receipts_open_idx ON provider_receipts (next_try_at) WHERE status = 'RECEIVED';

CREATE TABLE payment_transactions (
    id                      VARCHAR(64) PRIMARY KEY,
    order_id                VARCHAR(64) NOT NULL,
    buyer_id                VARCHAR(64) NOT NULL,
    amount                  BIGINT NOT NULL,
    currency                VARCHAR(8) NOT NULL DEFAULT 'VND',
    method                  INT NOT NULL DEFAULT 1,
    status                  INT NOT NULL DEFAULT 1,
    provider_reference      VARCHAR(128) NOT NULL DEFAULT '',
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    refunded_amount         BIGINT NOT NULL DEFAULT 0,
    settled_provider        VARCHAR(32),
    settled_provider_txn_id VARCHAR(128),
    xu_amount               BIGINT NOT NULL DEFAULT 0,
    refunded_xu             BIGINT NOT NULL DEFAULT 0,
    CONSTRAINT payment_transactions_receipt_fk
        FOREIGN KEY (settled_provider, settled_provider_txn_id) REFERENCES provider_receipts (provider, provider_txn_id),
    CONSTRAINT payment_transactions_refunded_amount_chk CHECK (
        refunded_amount >= 0 AND refunded_amount <= amount
    ),
    CONSTRAINT payment_transactions_xu_amount_chk CHECK (xu_amount >= 0),
    CONSTRAINT payment_transactions_refunded_xu_chk CHECK (refunded_xu >= 0 AND refunded_xu <= xu_amount),
    CONSTRAINT payment_transactions_partially_refunded_chk CHECK (
        status <> 5 OR (refunded_amount + refunded_xu > 0 AND refunded_amount + refunded_xu < amount + xu_amount)
    )
);

ALTER TABLE payment_transactions ADD CONSTRAINT payment_transactions_refunded_full_chk CHECK (
    status <> 4 OR (refunded_amount = amount AND refunded_xu = xu_amount)
) NOT VALID;

CREATE INDEX idx_payment_order_id ON payment_transactions (order_id);
CREATE INDEX idx_payment_buyer_id ON payment_transactions (buyer_id);
CREATE UNIQUE INDEX payment_transactions_open_order_uidx ON payment_transactions (order_id) WHERE status <> 6;
CREATE INDEX payment_transactions_updated_at_idx ON payment_transactions (updated_at, order_id);

CREATE TABLE payment_attempts (
    id            VARCHAR(64) PRIMARY KEY,
    buyer_id      VARCHAR(64) NOT NULL,
    method        INT NOT NULL,
    amount        BIGINT NOT NULL CHECK (amount > 0),
    currency      VARCHAR(8) NOT NULL DEFAULT 'VND',
    status        VARCHAR(16) NOT NULL
                  CHECK (status IN ('STARTED', 'SUPERSEDED', 'FAILED', 'EXPIRED', 'SETTLED')),
    provider      VARCHAR(32) NOT NULL,
    provider_ref  VARCHAR(128) NOT NULL DEFAULT '',
    redirect_url  TEXT NOT NULL DEFAULT '',
    expires_at    TIMESTAMPTZ NOT NULL,
    next_check_at TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL,
    updated_at    TIMESTAMPTZ NOT NULL
);

CREATE INDEX payment_attempts_check_idx ON payment_attempts (next_check_at) WHERE next_check_at IS NOT NULL;

CREATE TABLE payment_attempt_items (
    attempt_id     VARCHAR(64) NOT NULL REFERENCES payment_attempts (id),
    transaction_id VARCHAR(64) NOT NULL REFERENCES payment_transactions (id),
    amount         BIGINT NOT NULL CHECK (amount > 0),
    PRIMARY KEY (attempt_id, transaction_id)
);

CREATE INDEX payment_attempt_items_transaction_idx ON payment_attempt_items (transaction_id);

CREATE TABLE unmatched_money (
    id              TEXT PRIMARY KEY,
    provider        VARCHAR(32) NOT NULL,
    provider_txn_id VARCHAR(128) NOT NULL,
    transaction_id  VARCHAR(64) REFERENCES payment_transactions (id),
    amount          BIGINT NOT NULL CHECK (amount > 0),
    reason          VARCHAR(32) NOT NULL CHECK (reason IN (
                        'ORDER_CANCELLED', 'ORDER_NOT_PENDING', 'ALREADY_PAID',
                        'WRONG_AMOUNT', 'DUPLICATE_PAYMENT', 'UNKNOWN_ATTEMPT')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (provider, provider_txn_id) REFERENCES provider_receipts (provider, provider_txn_id)
);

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

CREATE TABLE provider_refunds (
    id                  TEXT PRIMARY KEY,
    provider            VARCHAR(32) NOT NULL,
    provider_txn_id     VARCHAR(128) NOT NULL,
    unmatched_id        TEXT UNIQUE REFERENCES unmatched_money (id),
    amount              BIGINT NOT NULL CHECK (amount > 0),
    status              VARCHAR(16) NOT NULL DEFAULT 'REQUESTED'
                        CHECK (status IN ('REQUESTED', 'SENT', 'SUCCEEDED', 'FAILED')),
    provider_refund_ref VARCHAR(128) NOT NULL DEFAULT '',
    tries               INT NOT NULL DEFAULT 0,
    next_try_at         TIMESTAMPTZ NOT NULL,
    last_error_code     VARCHAR(64) NOT NULL DEFAULT '',
    paid_by_hand        BOOLEAN NOT NULL DEFAULT false,
    note                VARCHAR(200) NOT NULL DEFAULT '',
    resolved_by         VARCHAR(64) NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (provider, provider_txn_id) REFERENCES provider_receipts (provider, provider_txn_id)
);

CREATE INDEX provider_refunds_receipt_idx ON provider_refunds (provider, provider_txn_id);
CREATE INDEX provider_refunds_due_idx ON provider_refunds (next_try_at) WHERE status IN ('REQUESTED', 'SENT');
CREATE INDEX provider_refunds_status_idx ON provider_refunds (status, created_at, id);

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
CREATE INDEX idx_payout_requests_status_created ON payout_requests (status, created_at, id);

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

ALTER TABLE wallet_ledger ADD CONSTRAINT wallet_ledger_reference_required_chk CHECK (
    type NOT IN ('ORDER_SETTLEMENT', 'REFUND_DEDUCTION', 'SUBSCRIPTION_FEE', 'COMMISSION', 'COMMISSION_REVERSAL',
                 'PLATFORM_VOUCHER_CLAWBACK', 'XU_CLAWBACK', 'COD_PLATFORM_SHARE', 'COD_SHARE_REVERSAL')
    OR reference_id IS NOT NULL
) NOT VALID;

CREATE INDEX idx_wallet_ledger_seller_id ON wallet_ledger (seller_id);
CREATE INDEX idx_wallet_ledger_seller_created ON wallet_ledger (seller_id, created_at DESC, id DESC);
CREATE UNIQUE INDEX uq_wallet_ledger_type_reference ON wallet_ledger (type, reference_id) WHERE reference_id IS NOT NULL;

CREATE TABLE cod_sales (
    order_id       VARCHAR(64) PRIMARY KEY,
    seller_id      VARCHAR(64) NOT NULL,
    cash_amount    BIGINT NOT NULL,
    xu_amount      BIGINT NOT NULL,
    voucher_amount BIGINT NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT cod_sales_amount_check CHECK (cash_amount >= 0 AND xu_amount >= 0 AND voucher_amount >= 0)
);

CREATE INDEX cod_sales_seller_idx ON cod_sales (seller_id, created_at);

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

CREATE TABLE reconciliation_items (
    rule        TEXT NOT NULL,
    subject_id  TEXT NOT NULL,
    ours        TEXT NOT NULL,
    theirs      TEXT NOT NULL,
    first_seen  TIMESTAMPTZ NOT NULL,
    last_seen   TIMESTAMPTZ NOT NULL,
    resolved_at TIMESTAMPTZ,
    PRIMARY KEY (rule, subject_id)
);

CREATE INDEX reconciliation_items_unresolved_idx ON reconciliation_items (rule) WHERE resolved_at IS NULL;

CREATE TABLE reconciliation_runs (
    id           BIGSERIAL PRIMARY KEY,
    period_from  TIMESTAMPTZ NOT NULL,
    period_to    TIMESTAMPTZ NOT NULL,
    nightly      BOOLEAN NOT NULL,
    succeeded_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX reconciliation_runs_nightly_idx ON reconciliation_runs (succeeded_at) WHERE nightly;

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

CREATE TABLE mock_provider_payments (
    provider_txn_id VARCHAR(128) PRIMARY KEY,
    attempt_id      VARCHAR(64) NOT NULL,
    amount          BIGINT NOT NULL CHECK (amount > 0),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX mock_provider_payments_attempt_idx ON mock_provider_payments (attempt_id);

CREATE TABLE mock_provider_refunds (
    id              TEXT PRIMARY KEY,
    provider_txn_id VARCHAR(128) NOT NULL REFERENCES mock_provider_payments (provider_txn_id),
    amount          BIGINT NOT NULL CHECK (amount > 0),
    sends           INT NOT NULL,
    paid            BOOLEAN NOT NULL
);
