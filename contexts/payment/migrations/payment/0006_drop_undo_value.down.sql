ALTER TABLE payment_refunds
    DROP CONSTRAINT payment_refunds_undo_chk,
    ADD COLUMN undo_value_undone BIGINT;

UPDATE payment_refunds SET undo_value_undone = undo_goods_undone WHERE undo_goods_paid IS NOT NULL;

ALTER TABLE payment_refunds
    ADD CONSTRAINT payment_refunds_undo_chk CHECK (
        num_nonnulls(undo_goods_paid, undo_goods_undone, undo_voucher_undone, undo_all_goods, undo_value_undone) IN (0, 5)
        AND (undo_goods_paid IS NULL OR (undo_goods_undone BETWEEN 0 AND undo_goods_paid AND undo_voucher_undone >= 0 AND undo_value_undone >= 0))
    );
