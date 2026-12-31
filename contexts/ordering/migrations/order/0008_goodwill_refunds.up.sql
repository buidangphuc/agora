ALTER TABLE orders
    DROP COLUMN direct_refunded_amount,
    DROP COLUMN xu_release_owed;
DROP TABLE order_direct_refunds;

ALTER TABLE order_returns
    ADD COLUMN kind TEXT NOT NULL DEFAULT 'goods',
    ADD CONSTRAINT order_returns_kind_check CHECK (kind IN ('goods', 'refund_only'));

ALTER TABLE order_undos
    DROP CONSTRAINT order_undos_kind_check,
    ADD COLUMN borne_by TEXT NOT NULL DEFAULT 'seller',
    ADD COLUMN note     TEXT NOT NULL DEFAULT '',
    ADD CONSTRAINT order_undos_borne_by_check CHECK (borne_by IN ('seller', 'agora')),
    ADD CONSTRAINT order_undos_kind_check CHECK (
        (kind = 'cancel' AND return_id IS NULL AND id = 'cancel:' || order_id)
        OR (kind = 'return' AND return_id IS NOT NULL AND id = 'return:' || return_id)
        OR (kind = 'goodwill' AND id LIKE 'rpc:_%' AND value > 0 AND note <> '' AND channel <> 'none'
            AND (channel = 'seller_cash') = (return_id IS NOT NULL)));
