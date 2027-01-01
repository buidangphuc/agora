ALTER TABLE provider_refunds DROP COLUMN version;
DROP TABLE reconciliation_amounts;
DROP TABLE wallet_adjustment_items;
DROP TABLE wallet_adjustments;
DROP TABLE seller_debts;
ALTER TABLE ledger_entries
    DROP CONSTRAINT ledger_entries_account_check,
    ADD CONSTRAINT ledger_entries_account_check CHECK (account IN ('seller', 'buyer_money', 'bank', 'commission', 'xu_cost',
        'voucher_cost', 'fee', 'compensation'));
ALTER TABLE ledger_batches
    DROP CONSTRAINT ledger_batches_kind_check,
    DROP CONSTRAINT ledger_batches_order_check,
    ADD CONSTRAINT ledger_batches_kind_check CHECK (kind IN ('sale', 'cod_sale', 'undo', 'cod_undo', 'compensation', 'compensation_cash',
        'compensation_back', 'payout', 'payout_back', 'fee')),
    ADD CONSTRAINT ledger_batches_order_check CHECK ((order_id = '') = (kind IN ('payout', 'payout_back', 'fee')));
DROP INDEX payout_requests_updated_idx;
DROP INDEX payout_requests_unclaimed_idx;
DROP INDEX payout_requests_transfer_code_uidx;
ALTER TABLE payout_requests
    DROP COLUMN updated_at,
    DROP COLUMN version,
    DROP COLUMN unclaimed,
    DROP COLUMN paid_at,
    DROP COLUMN approved_at,
    DROP COLUMN approved_by,
    DROP COLUMN reject_reason,
    DROP COLUMN failure,
    DROP COLUMN transfer_code;
DROP TABLE erased_accounts;
