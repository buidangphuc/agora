ALTER TABLE payment_refunds
    DROP CONSTRAINT payment_refunds_requested_amount_check,
    DROP CONSTRAINT payment_refunds_zero_only_return_chk,
    ADD CONSTRAINT payment_refunds_requested_amount_check CHECK (requested_amount > 0) NOT VALID,
    ADD CONSTRAINT payment_refunds_zero_only_return_chk CHECK (amount > 0 OR source = 'RETURN') NOT VALID;

ALTER TABLE payment_transactions DROP COLUMN xu_amount;
