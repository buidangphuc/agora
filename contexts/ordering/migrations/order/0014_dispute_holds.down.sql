ALTER TABLE order_undos
    DROP COLUMN awarded_value,
    DROP COLUMN ruled_at;

ALTER TABLE order_returns DROP COLUMN dispute_again_until;

DROP TABLE order_dispute_holds;
