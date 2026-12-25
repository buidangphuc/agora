CREATE TABLE cod_sales (
    order_id       VARCHAR(64) PRIMARY KEY,
    seller_id      VARCHAR(64) NOT NULL,
    cash_amount    BIGINT NOT NULL,
    xu_amount      BIGINT NOT NULL,
    voucher_amount BIGINT NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT cod_sales_amount_check CHECK (cash_amount >= 0 AND xu_amount >= 0 AND voucher_amount >= 0)
);

CREATE INDEX cod_sales_seller_idx ON cod_sales (seller_id, created_at);

CREATE TABLE cod_share_reversals (
    return_id      VARCHAR(64) PRIMARY KEY,
    order_id       VARCHAR(64) NOT NULL,
    seller_id      VARCHAR(64) NOT NULL,
    xu_amount      BIGINT NOT NULL,
    voucher_amount BIGINT NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT cod_share_reversals_amount_check CHECK (xu_amount >= 0 AND voucher_amount >= 0 AND xu_amount + voucher_amount > 0)
);

CREATE INDEX cod_share_reversals_order_idx ON cod_share_reversals (order_id);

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
        OR (type = 'COD_PLATFORM_SHARE' AND amount > 0)
        OR (type = 'COD_SHARE_REVERSAL' AND amount < 0)
    ),
    ADD CONSTRAINT wallet_ledger_reference_required_chk CHECK (
        type NOT IN ('ORDER_SETTLEMENT', 'REFUND_DEDUCTION', 'SUBSCRIPTION_FEE', 'COMMISSION', 'COMMISSION_REVERSAL',
                     'PLATFORM_VOUCHER_CLAWBACK', 'XU_CLAWBACK', 'COD_PLATFORM_SHARE', 'COD_SHARE_REVERSAL')
        OR reference_id IS NOT NULL
    ) NOT VALID;
