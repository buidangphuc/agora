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

CREATE TABLE mock_provider_refunds (
    id              TEXT PRIMARY KEY,
    provider_txn_id VARCHAR(128) NOT NULL REFERENCES mock_provider_payments (provider_txn_id),
    amount          BIGINT NOT NULL CHECK (amount > 0),
    sends           INT NOT NULL,
    paid            BOOLEAN NOT NULL
);
