DROP INDEX orders_released_idx;
DROP INDEX orders_cancelled_unreleased_idx;
DROP INDEX order_undos_updated_idx;
DROP INDEX order_undos_transfer_open_idx;
DROP INDEX order_undos_unbooked_idx;
DROP INDEX order_undos_next_ask_idx;

ALTER TABLE order_undos
    DROP CONSTRAINT order_undos_booking_check,
    DROP CONSTRAINT order_undos_money_state_check,
    DROP COLUMN booking_state,
    DROP COLUMN answer_version,
    DROP COLUMN answer_code,
    DROP COLUMN commission_back,
    DROP COLUMN seller_net,
    DROP COLUMN late_money,
    DROP COLUMN platform_voucher_goods,
    DROP COLUMN decided_event,
    DROP COLUMN ask_count,
    DROP COLUMN next_ask_at,
    DROP COLUMN updated_at,
    ADD CONSTRAINT order_undos_money_state_check CHECK (
        money_state = 'nothing_to_send'
        OR (channel = 'provider' AND money_state = 'to_send')
        OR (channel = 'none' AND money_state = 'not_collected')
        OR (channel = 'seller_cash' AND money_state IN ('seller_owes', 'seller_says_paid', 'seller_owes_ruled', 'cash_done', 'cash_closed')));
