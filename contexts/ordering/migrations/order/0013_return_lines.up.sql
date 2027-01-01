ALTER TABLE order_items
    ADD COLUMN position       INT    NOT NULL DEFAULT 0,
    ADD COLUMN goods_value    BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN reservation_id TEXT   NOT NULL DEFAULT '',
    ADD CONSTRAINT order_items_goods_value_check CHECK (goods_value >= 0);

WITH net AS (
    SELECT i.id, o.goods_paid,
           row_number() OVER w AS n,
           i.unit_price * i.quantity - i.bundle_discount AS own,
           sum(i.unit_price * i.quantity - i.bundle_discount) OVER w AS upto,
           sum(i.unit_price * i.quantity - i.bundle_discount) OVER (PARTITION BY i.order_id) AS whole
    FROM order_items i JOIN orders o ON o.id = i.order_id
    WINDOW w AS (PARTITION BY i.order_id ORDER BY i.id))
UPDATE order_items i SET position = net.n,
    goods_value = CASE WHEN net.whole > 0
        THEN div(net.goods_paid * net.upto, net.whole) - div(net.goods_paid * (net.upto - net.own), net.whole) ELSE 0 END
FROM net WHERE net.id = i.id;

WITH line AS (
    SELECT id, order_id, listing_id, variant_id, quantity,
           row_number() OVER (PARTITION BY order_id, listing_id, variant_id, quantity ORDER BY id) AS n
    FROM order_items),
held AS (
    SELECT id, order_id, listing_id, variant_id, quantity,
           row_number() OVER (PARTITION BY order_id, listing_id, variant_id, quantity ORDER BY id) AS n
    FROM order_reservations WHERE order_id IS NOT NULL)
UPDATE order_items i SET reservation_id = held.id
FROM line JOIN held USING (order_id, listing_id, variant_id, quantity, n)
WHERE line.id = i.id;

ALTER TABLE order_items
    ALTER COLUMN position DROP DEFAULT,
    ALTER COLUMN goods_value DROP DEFAULT,
    ADD CONSTRAINT order_items_order_position_key UNIQUE (order_id, position);
CREATE UNIQUE INDEX order_items_reservation_key ON order_items (reservation_id) WHERE reservation_id <> '';

ALTER TABLE order_returns ADD COLUMN request_key TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX order_returns_request_key ON order_returns (order_id, request_key) WHERE request_key <> '';
UPDATE order_returns SET kind = 'refund_only' WHERE kind = 'goods';

CREATE TABLE order_return_lines (
    return_id     TEXT NOT NULL REFERENCES order_returns (id) ON DELETE CASCADE,
    order_item_id TEXT NOT NULL REFERENCES order_items (id) ON DELETE CASCADE,
    quantity      INT  NOT NULL,
    PRIMARY KEY (return_id, order_item_id),
    CONSTRAINT order_return_lines_quantity_check CHECK (quantity > 0)
);

ALTER TABLE order_undos
    ADD COLUMN asked_value    BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN stock_state    TEXT        NOT NULL DEFAULT 'none',
    ADD COLUMN stock_state_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD CONSTRAINT order_undos_asked_check CHECK (asked_value >= 0),
    ADD CONSTRAINT order_undos_stock_state_check CHECK (
        stock_state = 'none' OR (kind = 'return' AND stock_state IN ('waiting_seller', 'owed', 'returned', 'written_off')));
UPDATE order_undos u SET asked_value = r.refund_amount FROM order_returns r WHERE r.id = u.return_id AND u.kind = 'return';
CREATE INDEX order_undos_stock_owed_idx ON order_undos (id) WHERE stock_state = 'owed';

CREATE TABLE order_undo_lines (
    undo_id          TEXT    NOT NULL REFERENCES order_undos (id) ON DELETE CASCADE,
    order_item_id    TEXT    NOT NULL REFERENCES order_items (id) ON DELETE CASCADE,
    quantity         INT     NOT NULL,
    goods_value      BIGINT  NOT NULL,
    counts_as_undone BOOLEAN NOT NULL,
    restock_quantity INT,
    PRIMARY KEY (undo_id, order_item_id),
    CONSTRAINT order_undo_lines_quantity_check CHECK (quantity > 0 AND goods_value >= 0),
    CONSTRAINT order_undo_lines_restock_check CHECK (restock_quantity BETWEEN 0 AND quantity)
);
