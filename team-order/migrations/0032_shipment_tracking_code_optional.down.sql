UPDATE shipments SET tracking_code = id WHERE tracking_code IS NULL;
ALTER TABLE shipments ALTER COLUMN tracking_code SET NOT NULL;
