ALTER TABLE wallet_ledger
    DROP CONSTRAINT wallet_ledger_type_sign_chk,
    DROP CONSTRAINT wallet_ledger_reference_required_chk,
    ADD CONSTRAINT wallet_ledger_type_sign_chk CHECK (
        (type = 'ORDER_SETTLEMENT' AND amount > 0)
        OR (type = 'REFUND_DEDUCTION' AND amount < 0)
        OR (type = 'PAYOUT' AND (amount < 0 OR (status = 'REJECTED' AND amount > 0)))
        OR (type = 'SUBSCRIPTION_FEE' AND amount < 0)
        OR (type = 'COMMISSION' AND amount < 0)
        OR (type = 'COMMISSION_REVERSAL' AND amount > 0)
        OR (type = 'PLATFORM_VOUCHER_CLAWBACK' AND amount < 0)
    ) NOT VALID,
    ADD CONSTRAINT wallet_ledger_reference_required_chk CHECK (
        type NOT IN ('ORDER_SETTLEMENT', 'REFUND_DEDUCTION', 'SUBSCRIPTION_FEE', 'COMMISSION', 'COMMISSION_REVERSAL', 'PLATFORM_VOUCHER_CLAWBACK')
        OR reference_id IS NOT NULL
    ) NOT VALID;

ALTER TABLE payment_refunds
    DROP CONSTRAINT payment_refunds_applied_chk,
    DROP CONSTRAINT payment_refunds_zero_only_return_chk,
    DROP COLUMN xu_amount,
    ADD CONSTRAINT payment_refunds_applied_chk CHECK (amount >= 0 AND amount <= requested_amount),
    ADD CONSTRAINT payment_refunds_zero_only_return_chk CHECK (
        amount > 0 OR source = 'RETURN' OR (source = 'ORDER_CANCEL' AND requested_amount = 0)
    ) NOT VALID;

ALTER TABLE payment_transactions
    DROP CONSTRAINT payment_transactions_refunded_xu_chk,
    DROP CONSTRAINT payment_transactions_partially_refunded_chk,
    DROP CONSTRAINT payment_transactions_refunded_full_chk,
    DROP COLUMN refunded_xu,
    ADD CONSTRAINT payment_transactions_partially_refunded_chk CHECK (
        status <> 5 OR (refunded_amount > 0 AND refunded_amount < amount)
    ) NOT VALID,
    ADD CONSTRAINT payment_transactions_refunded_full_chk CHECK (
        status <> 4 OR refunded_amount = amount
    ) NOT VALID;
