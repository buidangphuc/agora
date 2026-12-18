ALTER TABLE voucher_reservations ADD COLUMN IF NOT EXISTS order_id TEXT NOT NULL DEFAULT '';
ALTER TABLE voucher_reservations ADD COLUMN IF NOT EXISTS bound_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS voucher_reservations_live_idx ON voucher_reservations (voucher_id) WHERE status = 'reserved';
