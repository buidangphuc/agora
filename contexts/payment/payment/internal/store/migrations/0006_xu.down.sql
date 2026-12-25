DELETE FROM payment_refunds WHERE requested_amount = 0;

ALTER TABLE payment_refunds
    DROP CONSTRAINT payment_refunds_requested_amount_check,
    DROP CONSTRAINT payment_refunds_zero_only_return_chk,
    ADD CONSTRAINT payment_refunds_requested_amount_check CHECK (requested_amount > 0),
    ADD CONSTRAINT payment_refunds_zero_only_return_chk CHECK (amount > 0 OR source = 'RETURN');

ALTER TABLE payment_transactions DROP COLUMN xu_amount;
