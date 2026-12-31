ALTER TABLE payment_refunds
    DROP CONSTRAINT payment_refunds_zero_only_return_chk,
    ADD CONSTRAINT payment_refunds_zero_chk CHECK (
        amount + xu_amount > 0 OR source IN ('RETURN', 'SELLER_OR_ADMIN') OR (source = 'ORDER_CANCEL' AND requested_amount = 0)
    );
