DROP INDEX IF EXISTS orders_voucher_unsettled_idx;
ALTER TABLE orders DROP COLUMN IF EXISTS voucher_settle_state;
