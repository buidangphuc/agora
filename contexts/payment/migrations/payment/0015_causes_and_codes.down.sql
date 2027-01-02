ALTER TABLE wallet_adjustment_items DROP CONSTRAINT wallet_adjustment_items_rule_check;
ALTER TABLE wallet_adjustments DROP CONSTRAINT wallet_adjustments_rule_check;
ALTER TABLE reconciliation_amounts DROP CONSTRAINT reconciliation_amounts_rule_check;
ALTER TABLE reconciliation_items DROP CONSTRAINT reconciliation_items_rule_check;
ALTER TABLE payment_account_status DROP CONSTRAINT payment_account_status_status_check;
ALTER TABLE payment_transactions
    DROP CONSTRAINT payment_transactions_currency_check,
    DROP CONSTRAINT payment_transactions_method_check,
    DROP CONSTRAINT payment_transactions_status_check;
ALTER TABLE payment_attempts
    DROP CONSTRAINT payment_attempts_provider_check,
    DROP CONSTRAINT payment_attempts_currency_check,
    DROP CONSTRAINT payment_attempts_method_check;
ALTER TABLE unmatched_money DROP CONSTRAINT unmatched_money_provider_check;
ALTER TABLE provider_receipts DROP CONSTRAINT provider_receipts_provider_check;
ALTER TABLE provider_refunds
    DROP CONSTRAINT provider_refunds_provider_check,
    DROP CONSTRAINT provider_refunds_bank_reference_form_check,
    DROP COLUMN by_hand_reason;
DROP INDEX provider_refunds_bank_reference_uidx;
ALTER TABLE payout_requests
    DROP CONSTRAINT payout_requests_account_check,
    DROP CONSTRAINT payout_requests_bank_code_check,
    DROP CONSTRAINT payout_requests_failure_words_check,
    DROP CONSTRAINT payout_requests_reject_words_check;
