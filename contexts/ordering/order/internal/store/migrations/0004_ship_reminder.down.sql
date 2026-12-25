DROP INDEX orders_ship_by_unreminded_idx;
ALTER TABLE orders DROP COLUMN ship_reminder_sent_at;
