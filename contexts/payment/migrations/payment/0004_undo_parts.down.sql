ALTER TABLE payment_refunds
    DROP CONSTRAINT payment_refunds_undo_chk,
    DROP COLUMN undo_goods_paid,
    DROP COLUMN undo_goods_undone,
    DROP COLUMN undo_voucher_undone,
    DROP COLUMN undo_all_goods,
    DROP COLUMN undo_value_undone;
