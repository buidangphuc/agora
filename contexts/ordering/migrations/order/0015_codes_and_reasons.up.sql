ALTER TABLE order_undos
    ADD COLUMN goodwill_reason TEXT NOT NULL DEFAULT '',
    ADD COLUMN close_reason    TEXT NOT NULL DEFAULT '';
ALTER TABLE order_dispute_holds ADD COLUMN staff_reason TEXT NOT NULL DEFAULT '';

UPDATE order_undos SET goodwill_reason = 'other' WHERE kind = 'goodwill';
UPDATE order_undos SET close_reason = 'other' WHERE money_state = 'cash_closed' AND cash_close_note <> '';
UPDATE order_dispute_holds SET staff_reason = 'other' WHERE close_reason = 'closed_by_staff';
UPDATE order_returns SET status = 6 WHERE status IN (4, 5);
UPDATE order_returns SET reason_code = '' WHERE reason_code NOT IN ('', 'damaged', 'wrong_item', 'not_received', 'changed_mind', 'other', 'defective');
UPDATE order_returns SET reject_code = '' WHERE reject_code NOT IN ('', 'not_as_claimed', 'goods_used', 'not_enough_proof', 'settled_with_buyer', 'other');

UPDATE orders
SET shipping_address = (shipping_address - 'province_code' - 'ward_code')
        || '{"recipient_name": "", "phone": "", "street": "", "ward_name": "", "province_name": ""}'::jsonb,
    buyer_erased = true
WHERE buyer_erased
    OR (shipping_address->>'street' = 'Đã xóa'
        AND COALESCE(shipping_address->>'province_code', '0') = '0'
        AND COALESCE(shipping_address->>'ward_code', '') = '');
UPDATE orders SET voucher_code = upper(btrim(voucher_code)), platform_voucher_code = upper(btrim(platform_voucher_code))
WHERE voucher_code <> upper(btrim(voucher_code)) OR platform_voucher_code <> upper(btrim(platform_voucher_code));
UPDATE order_returns SET reason = '' WHERE reason = 'Đã xóa';

ALTER TABLE order_undos
    DROP CONSTRAINT order_undos_kind_check,
    ADD CONSTRAINT order_undos_kind_check CHECK (
        (kind = 'cancel' AND return_id IS NULL AND id = 'cancel:' || order_id)
        OR (kind = 'return' AND return_id IS NOT NULL AND id = 'return:' || return_id)
        OR (kind = 'goodwill' AND id LIKE 'rpc:_%' AND value > 0 AND channel <> 'none'
            AND (channel = 'seller_cash') = (return_id IS NOT NULL))),
    ADD CONSTRAINT order_undos_goodwill_reason_check CHECK (goodwill_reason IN
        ('', 'late_delivery', 'minor_damage', 'service_failure', 'price_error', 'platform_fault', 'other')),
    ADD CONSTRAINT order_undos_close_reason_check CHECK (close_reason IN
        ('', 'proof_accepted', 'agreed', 'unreachable', 'opened_by_mistake', 'other')),
    ADD CONSTRAINT order_undos_answer_code_check CHECK (answer_code IN
        ('', 'no_settled_payment', 'above_payment', 'above_receipt', 'sale_mismatch', 'invalid_undo'));

UPDATE order_undos SET note = '' WHERE note = 'Đã xóa';
UPDATE order_undos SET cash_close_note = '' WHERE cash_close_note = 'Đã xóa';

ALTER TABLE order_dispute_holds
    DROP CONSTRAINT order_dispute_holds_staff_check,
    ADD CONSTRAINT order_dispute_holds_staff_check CHECK (
        (close_note = '' OR close_reason = 'closed_by_staff')
        AND (dispute_until IS NULL OR close_reason IN ('closed_by_staff', 'dispute_rejected'))),
    ADD CONSTRAINT order_dispute_holds_staff_reason_check CHECK (staff_reason IN
        ('', 'proof_accepted', 'agreed', 'unreachable', 'opened_by_mistake', 'other'));

UPDATE order_dispute_holds SET close_note = '' WHERE close_note = 'Đã xóa';

ALTER TABLE order_returns
    ADD CONSTRAINT order_returns_status_check CHECK (status IN (1, 2, 3, 6, 7)),
    ADD CONSTRAINT order_returns_reason_code_check CHECK (reason_code IN
        ('', 'damaged', 'wrong_item', 'not_received', 'changed_mind', 'other', 'defective')),
    ADD CONSTRAINT order_returns_reject_code_check CHECK (reject_code IN
        ('', 'not_as_claimed', 'goods_used', 'not_enough_proof', 'settled_with_buyer', 'other'));
ALTER TABLE orders
    ADD CONSTRAINT orders_cancel_reason_check CHECK (cancel_reason IN (0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12)),
    ADD CONSTRAINT orders_payment_method_check CHECK (payment_method IN (0, 1, 2, 3, 4, 5)),
    ADD CONSTRAINT orders_voucher_settle_state_check CHECK (voucher_settle_state IN (0, 1, 2));
ALTER TABLE order_sagas ADD CONSTRAINT order_sagas_status_check CHECK (status IN (1, 2, 3, 4));
ALTER TABLE order_reservations ADD CONSTRAINT order_reservations_status_check CHECK (status IN (1, 2, 3, 4, 5, 6, 7));
