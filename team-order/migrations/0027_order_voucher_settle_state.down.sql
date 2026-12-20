ALTER TABLE order_sagas DROP COLUMN IF EXISTS voucher_holds;
ALTER TABLE orders DROP COLUMN IF EXISTS voucher_settle_state;
