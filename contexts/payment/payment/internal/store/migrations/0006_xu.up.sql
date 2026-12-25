ALTER TABLE payment_transactions
    ADD COLUMN xu_amount BIGINT NOT NULL DEFAULT 0,
    ADD CONSTRAINT payment_transactions_xu_amount_chk CHECK (xu_amount >= 0);

ALTER TABLE payment_refunds
    DROP CONSTRAINT payment_refunds_requested_amount_check,
    DROP CONSTRAINT payment_refunds_zero_only_return_chk,
    ADD CONSTRAINT payment_refunds_requested_amount_check CHECK (
        requested_amount > 0 OR (requested_amount = 0 AND source = 'ORDER_CANCEL')
    ),
    ADD CONSTRAINT payment_refunds_zero_only_return_chk CHECK (
        amount > 0 OR source = 'RETURN' OR (source = 'ORDER_CANCEL' AND requested_amount = 0)
    );
