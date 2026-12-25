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
        OR (type = 'XU_CLAWBACK' AND amount < 0)
    ) NOT VALID,
    ADD CONSTRAINT wallet_ledger_reference_required_chk CHECK (
        type NOT IN ('ORDER_SETTLEMENT', 'REFUND_DEDUCTION', 'SUBSCRIPTION_FEE', 'COMMISSION', 'COMMISSION_REVERSAL',
                     'PLATFORM_VOUCHER_CLAWBACK', 'XU_CLAWBACK')
        OR reference_id IS NOT NULL
    ) NOT VALID;

DROP TABLE cod_share_reversals;
DROP TABLE cod_shares;
