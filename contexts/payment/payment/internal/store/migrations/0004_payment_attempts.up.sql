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

ALTER TABLE payment_transactions
    ADD COLUMN settled_provider VARCHAR(32),
    ADD COLUMN settled_provider_txn_id VARCHAR(128),
    ADD CONSTRAINT payment_transactions_receipt_fk
        FOREIGN KEY (settled_provider, settled_provider_txn_id)
        REFERENCES provider_receipts (provider, provider_txn_id);

CREATE TABLE mock_provider_payments (
    provider_txn_id VARCHAR(128) PRIMARY KEY,
    attempt_id      VARCHAR(64) NOT NULL,
    amount          BIGINT NOT NULL CHECK (amount > 0),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX mock_provider_payments_attempt_idx ON mock_provider_payments (attempt_id);
