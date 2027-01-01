DROP TABLE order_undo_lines;
DROP INDEX order_undos_stock_owed_idx;
ALTER TABLE order_undos
    DROP CONSTRAINT order_undos_stock_state_check,
    DROP CONSTRAINT order_undos_asked_check,
    DROP COLUMN stock_state_at,
    DROP COLUMN stock_state,
    DROP COLUMN asked_value;

DROP TABLE order_return_lines;
DROP INDEX order_returns_request_key;
ALTER TABLE order_returns DROP COLUMN request_key;

DROP INDEX order_items_reservation_key;
ALTER TABLE order_items
    DROP CONSTRAINT order_items_order_position_key,
    DROP CONSTRAINT order_items_goods_value_check,
    DROP COLUMN reservation_id,
    DROP COLUMN goods_value,
    DROP COLUMN position;
