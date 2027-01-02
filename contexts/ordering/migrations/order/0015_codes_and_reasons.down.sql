ALTER TABLE order_reservations DROP CONSTRAINT order_reservations_status_check;
ALTER TABLE order_sagas DROP CONSTRAINT order_sagas_status_check;
ALTER TABLE orders
    DROP CONSTRAINT orders_cancel_reason_check,
    DROP CONSTRAINT orders_payment_method_check,
    DROP CONSTRAINT orders_voucher_settle_state_check;
ALTER TABLE order_returns
    DROP CONSTRAINT order_returns_status_check,
    DROP CONSTRAINT order_returns_reason_code_check,
    DROP CONSTRAINT order_returns_reject_code_check;

UPDATE order_undos SET note = '-' WHERE kind = 'goodwill' AND note = '';
UPDATE order_dispute_holds SET close_note = '-' WHERE close_reason = 'closed_by_staff' AND close_note = '';

ALTER TABLE order_dispute_holds
    DROP CONSTRAINT order_dispute_holds_staff_reason_check,
    DROP CONSTRAINT order_dispute_holds_staff_check,
    ADD CONSTRAINT order_dispute_holds_staff_check CHECK (
        (close_reason = 'closed_by_staff') = (close_note <> '')
        AND (dispute_until IS NULL OR close_reason IN ('closed_by_staff', 'dispute_rejected'))),
    DROP COLUMN staff_reason;
ALTER TABLE order_undos
    DROP CONSTRAINT order_undos_answer_code_check,
    DROP CONSTRAINT order_undos_close_reason_check,
    DROP CONSTRAINT order_undos_goodwill_reason_check,
    DROP CONSTRAINT order_undos_kind_check,
    ADD CONSTRAINT order_undos_kind_check CHECK (
        (kind = 'cancel' AND return_id IS NULL AND id = 'cancel:' || order_id)
        OR (kind = 'return' AND return_id IS NOT NULL AND id = 'return:' || return_id)
        OR (kind = 'goodwill' AND id LIKE 'rpc:_%' AND value > 0 AND note <> '' AND channel <> 'none'
            AND (channel = 'seller_cash') = (return_id IS NOT NULL))),
    DROP COLUMN goodwill_reason,
    DROP COLUMN close_reason;
