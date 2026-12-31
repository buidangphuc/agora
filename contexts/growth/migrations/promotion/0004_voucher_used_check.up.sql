ALTER TABLE vouchers ADD CONSTRAINT vouchers_used_check CHECK (used >= 0);
