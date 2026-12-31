CREATE TABLE ledger_batches (
    batch_id            TEXT PRIMARY KEY,
    kind                TEXT NOT NULL CONSTRAINT ledger_batches_kind_check CHECK (kind IN ('sale', 'cod_sale', 'undo', 'cod_undo',
                            'compensation', 'compensation_cash', 'compensation_back', 'payout', 'payout_back', 'fee')),
    seller_id           TEXT NOT NULL CHECK (seller_id <> ''),
    order_id            TEXT NOT NULL DEFAULT '',
    reference_id        TEXT NOT NULL CHECK (reference_id <> ''),
    commission_rate_bps INTEGER NOT NULL DEFAULT 0,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT ledger_batches_order_check CHECK ((order_id = '') = (kind IN ('payout', 'payout_back', 'fee')))
);
CREATE INDEX ledger_batches_seller_idx ON ledger_batches (seller_id, created_at DESC, batch_id DESC);
CREATE INDEX ledger_batches_reference_idx ON ledger_batches (reference_id);
CREATE INDEX ledger_batches_order_idx ON ledger_batches (order_id) WHERE order_id <> '';
CREATE INDEX ledger_batches_created_idx ON ledger_batches (created_at);

CREATE TABLE ledger_entries (
    batch_id TEXT NOT NULL REFERENCES ledger_batches (batch_id),
    account  TEXT NOT NULL CONSTRAINT ledger_entries_account_check CHECK (account IN ('seller', 'buyer_money', 'bank', 'commission',
                 'xu_cost', 'voucher_cost', 'fee', 'compensation')),
    owner_id TEXT NOT NULL,
    order_id TEXT NOT NULL DEFAULT '',
    amount   BIGINT NOT NULL CHECK (amount <> 0),
    PRIMARY KEY (batch_id, account, owner_id),
    CONSTRAINT ledger_entries_owner_check CHECK ((account = 'seller') = (owner_id <> ''))
);
CREATE INDEX ledger_entries_seller_idx ON ledger_entries (owner_id, order_id) INCLUDE (amount) WHERE account = 'seller';

CREATE FUNCTION ledger_batch_is_balanced() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    id TEXT := COALESCE(NEW.batch_id, OLD.batch_id);
BEGIN
    IF (SELECT SUM(amount) FROM ledger_entries WHERE batch_id = id) <> 0 THEN
        RAISE EXCEPTION 'ledger batch % does not sum to 0', id USING ERRCODE = 'check_violation', CONSTRAINT = 'ledger_entries_balance_check';
    END IF;
    RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER ledger_entries_balance_check AFTER INSERT OR UPDATE OR DELETE ON ledger_entries
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION ledger_batch_is_balanced();

CREATE TABLE payment_undos (
    undo_id                TEXT PRIMARY KEY,
    order_id               TEXT NOT NULL,
    seller_id              TEXT NOT NULL,
    payment_id             VARCHAR(64) REFERENCES payment_transactions (id),
    transfer_id            TEXT REFERENCES provider_refunds (id),
    return_id              TEXT NOT NULL DEFAULT '',
    seq                    INT NOT NULL,
    kind                   TEXT NOT NULL,
    channel                TEXT NOT NULL,
    borne_by               TEXT NOT NULL,
    before_value           BIGINT NOT NULL,
    asked_value            BIGINT NOT NULL,
    goods_value            BIGINT NOT NULL,
    shipping_value         BIGINT NOT NULL,
    money                  BIGINT NOT NULL,
    xu                     BIGINT NOT NULL,
    platform_voucher       BIGINT NOT NULL,
    platform_voucher_goods BIGINT NOT NULL,
    order_value            BIGINT NOT NULL,
    goods_paid             BIGINT NOT NULL,
    goods_undone           BIGINT NOT NULL,
    all_goods_undone       BOOLEAN NOT NULL,
    state                  TEXT NOT NULL,
    code                   TEXT NOT NULL DEFAULT '',
    transfer_state         TEXT NOT NULL DEFAULT '',
    cash_state             TEXT NOT NULL DEFAULT '',
    late_money             BIGINT NOT NULL DEFAULT 0,
    commission_back        BIGINT NOT NULL DEFAULT 0,
    seller_net             BIGINT NOT NULL DEFAULT 0,
    version                INT NOT NULL DEFAULT 1,
    decided_at             TIMESTAMPTZ NOT NULL,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT payment_undos_state_check CHECK ((state = 'booked' AND code = '') OR (state = 'refused' AND code IN
        ('invalid_undo', 'no_settled_payment', 'sale_mismatch', 'above_payment', 'above_receipt'))),
    CONSTRAINT payment_undos_transfer_state_check CHECK (transfer_state IN
        ('', 'nothing_to_send', 'not_collected', 'on_the_way', 'paid', 'stuck', 'paid_by_hand')),
    CONSTRAINT payment_undos_cash_state_check CHECK (cash_state IN ('', 'cash_done', 'cash_closed')),
    CONSTRAINT payment_undos_booked_check CHECK (state = 'refused' OR (
        kind IN ('cancel', 'return', 'goodwill') AND channel IN ('provider', 'seller_cash', 'none') AND borne_by IN ('seller', 'agora')
        AND LEAST(before_value, goods_value, shipping_value, money, xu, platform_voucher, late_money, commission_back) >= 0
        AND money + xu = goods_value + shipping_value AND platform_voucher_goods BETWEEN 0 AND platform_voucher
        AND goods_undone BETWEEN goods_value AND goods_paid AND before_value + money + xu <= order_value
        AND (channel = 'seller_cash') = (transfer_state = ''))),
    CONSTRAINT payment_undos_payment_check CHECK (state = 'refused' OR (
        (channel <> 'provider' OR payment_id IS NOT NULL) AND (channel <> 'seller_cash' OR payment_id IS NULL)
        AND (transfer_state <> 'not_collected' OR payment_id IS NULL)
        AND (late_money = 0 OR (channel = 'none' AND payment_id IS NOT NULL AND transfer_id IS NOT NULL))))
);
CREATE INDEX payment_undos_order_idx ON payment_undos (order_id, seq);
CREATE INDEX payment_undos_payment_idx ON payment_undos (payment_id) WHERE payment_id IS NOT NULL;
CREATE UNIQUE INDEX payment_undos_transfer_idx ON payment_undos (transfer_id) WHERE transfer_id IS NOT NULL;

ALTER TABLE provider_refunds
    ADD COLUMN bank_reference VARCHAR(64) NOT NULL DEFAULT '',
    ADD CONSTRAINT provider_refunds_by_hand_check CHECK (NOT paid_by_hand OR bank_reference <> '') NOT VALID;
