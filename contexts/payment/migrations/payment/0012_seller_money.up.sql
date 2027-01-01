CREATE TABLE erased_accounts (
    user_id   TEXT PRIMARY KEY,
    erased_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);

ALTER TABLE payout_requests
    ADD COLUMN transfer_code  TEXT NOT NULL DEFAULT '',
    ADD COLUMN failure        TEXT NOT NULL DEFAULT '',
    ADD COLUMN reject_reason  TEXT NOT NULL DEFAULT '',
    ADD COLUMN approved_by    TEXT NOT NULL DEFAULT '',
    ADD COLUMN approved_at    TIMESTAMPTZ,
    ADD COLUMN paid_at        TIMESTAMPTZ,
    ADD COLUMN unclaimed      BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN version        INT NOT NULL DEFAULT 1,
    ADD COLUMN updated_at     TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp();
CREATE UNIQUE INDEX payout_requests_transfer_code_uidx ON payout_requests (transfer_code) WHERE transfer_code <> '';
CREATE INDEX payout_requests_unclaimed_idx ON payout_requests (created_at, id) WHERE unclaimed;
CREATE INDEX payout_requests_updated_idx ON payout_requests (updated_at);

ALTER TABLE ledger_batches
    DROP CONSTRAINT ledger_batches_kind_check,
    DROP CONSTRAINT ledger_batches_order_check,
    ADD CONSTRAINT ledger_batches_kind_check CHECK (kind IN ('sale', 'cod_sale', 'undo', 'cod_undo', 'compensation', 'compensation_cash',
        'compensation_back', 'payout', 'payout_back', 'payout_unclaimed', 'fee', 'adjustment', 'repayment', 'write_off')),
    ADD CONSTRAINT ledger_batches_order_check CHECK (kind = 'adjustment' OR
        (order_id = '') = (kind IN ('payout', 'payout_back', 'payout_unclaimed', 'fee', 'repayment', 'write_off')));
ALTER TABLE ledger_entries
    DROP CONSTRAINT ledger_entries_account_check,
    ADD CONSTRAINT ledger_entries_account_check CHECK (account IN ('seller', 'buyer_money', 'bank', 'commission', 'xu_cost',
        'voucher_cost', 'fee', 'compensation', 'adjustment'));

CREATE TABLE seller_debts (
    id             TEXT PRIMARY KEY,
    seller_id      TEXT NOT NULL CHECK (seller_id <> ''),
    cause          TEXT NOT NULL CHECK (cause IN ('refund', 'correction')),
    cause_batch_id TEXT NOT NULL REFERENCES ledger_batches (batch_id),
    order_id       TEXT NOT NULL DEFAULT '',
    peak_amount    BIGINT NOT NULL CHECK (peak_amount > 0),
    opened_at      TIMESTAMPTZ NOT NULL,
    closed_at      TIMESTAMPTZ CHECK (closed_at >= opened_at)
);
CREATE UNIQUE INDEX seller_debts_open_uidx ON seller_debts (seller_id) WHERE closed_at IS NULL;
CREATE INDEX seller_debts_age_idx ON seller_debts (opened_at, id) WHERE closed_at IS NULL;

CREATE TABLE wallet_adjustments (
    id                  TEXT PRIMARY KEY,
    idempotency_key     TEXT NOT NULL UNIQUE,
    seller_id           TEXT NOT NULL CHECK (seller_id <> ''),
    order_id            TEXT NOT NULL DEFAULT '',
    amount              BIGINT NOT NULL CHECK (amount <> 0),
    reason              TEXT NOT NULL CHECK (reason IN ('wrong_booking', 'debt_repaid', 'debt_written_off')),
    corrects_batch_id   TEXT REFERENCES ledger_batches (batch_id),
    reconciliation_rule TEXT,
    reconciliation_subject TEXT,
    debt_id             TEXT REFERENCES seller_debts (id),
    requested_by        TEXT NOT NULL CHECK (requested_by <> ''),
    approved_by         TEXT NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT wallet_adjustments_target_check CHECK (
        num_nonnulls(corrects_batch_id, reconciliation_rule) = CASE WHEN reason = 'wrong_booking' THEN 1 ELSE 0 END
        AND (reconciliation_rule IS NULL) = (reconciliation_subject IS NULL)),
    CONSTRAINT wallet_adjustments_debt_check CHECK (
        CASE reason WHEN 'wrong_booking' THEN debt_id IS NULL WHEN 'debt_written_off' THEN debt_id IS NOT NULL ELSE true END
        AND (reason = 'wrong_booking' OR (amount > 0 AND order_id = ''))),
    CONSTRAINT wallet_adjustments_second_person_check CHECK (approved_by <> requested_by)
);
CREATE UNIQUE INDEX wallet_adjustments_batch_uidx ON wallet_adjustments (corrects_batch_id) WHERE corrects_batch_id IS NOT NULL;
CREATE INDEX wallet_adjustments_created_idx ON wallet_adjustments (created_at DESC, id DESC);
CREATE INDEX wallet_adjustments_seller_idx ON wallet_adjustments (seller_id, created_at DESC, id DESC);

CREATE TABLE wallet_adjustment_items (
    adjustment_id TEXT NOT NULL REFERENCES wallet_adjustments (id),
    rule          TEXT NOT NULL,
    subject_id    TEXT NOT NULL,
    ours          TEXT NOT NULL,
    theirs        TEXT NOT NULL,
    PRIMARY KEY (adjustment_id, rule, subject_id)
);
CREATE INDEX wallet_adjustment_items_subject_idx ON wallet_adjustment_items (rule, subject_id);

CREATE TABLE reconciliation_amounts (
    rule        TEXT NOT NULL,
    subject_id  TEXT NOT NULL,
    ours        TEXT NOT NULL,
    theirs      TEXT NOT NULL,
    seller_id   TEXT NOT NULL,
    order_id    TEXT NOT NULL DEFAULT '',
    amount      BIGINT NOT NULL,
    compared_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (rule, subject_id)
);

ALTER TABLE provider_refunds ADD COLUMN version INT NOT NULL DEFAULT 1;

INSERT INTO seller_debts (id, seller_id, cause, cause_batch_id, order_id, peak_amount, opened_at)
SELECT gen_random_uuid()::text, s.owner_id, 'refund', c.batch_id, c.order_id, -s.net, c.created_at
FROM (SELECT owner_id, SUM(amount)::bigint AS net FROM ledger_entries WHERE account = 'seller' GROUP BY owner_id HAVING SUM(amount) < 0) s
CROSS JOIN LATERAL (SELECT b.batch_id, b.order_id, b.created_at FROM ledger_batches b JOIN ledger_entries e USING (batch_id)
    WHERE e.account = 'seller' AND e.owner_id = s.owner_id AND e.amount < 0 ORDER BY b.created_at DESC, b.batch_id DESC LIMIT 1) c;
