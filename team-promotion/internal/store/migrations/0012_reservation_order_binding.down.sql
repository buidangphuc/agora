DROP INDEX IF EXISTS voucher_reservations_live_idx;
ALTER TABLE voucher_reservations DROP COLUMN IF EXISTS bound_at;
ALTER TABLE voucher_reservations DROP COLUMN IF EXISTS order_id;
