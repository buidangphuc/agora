UPDATE payout_requests SET
    account_number = regexp_replace(account_number, '[\s.-]', '', 'g'),
    account_name = btrim(regexp_replace(upper(translate(regexp_replace(normalize(account_name, NFD), '[\u0300-\u036F]', '', 'g'), 'đĐ', 'DD')), '\s+', ' ', 'g'))
    WHERE account_number <> '' OR account_name <> '';
UPDATE payout_requests SET account_number = '', account_name = ''
    WHERE account_number !~ '^[0-9]{6,19}$' OR account_name = '' OR account_name ~ '[\u00C0-\u024F\u1E00-\u1EFF]'
        OR bank_code NOT IN ('ACB', 'BIDV', 'CTG', 'MB', 'STB', 'TCB', 'TPB', 'VBA', 'VCB', 'VPB');
UPDATE payout_requests SET bank_code = 'VCB'
    WHERE bank_code NOT IN ('ACB', 'BIDV', 'CTG', 'MB', 'STB', 'TCB', 'TPB', 'VBA', 'VCB', 'VPB');
UPDATE payout_requests SET failure = 'bank_refused' WHERE failure NOT IN
    ('', 'account_not_found', 'account_closed', 'name_mismatch', 'bank_refused', 'not_sent', 'returned_by_bank');
UPDATE payout_requests SET reject_reason = 'other' WHERE reject_reason NOT IN
    ('', 'wrong_account', 'not_covered', 'under_review', 'on_request', 'other');
UPDATE payment_transactions SET currency = 'VND' WHERE currency <> 'VND';
UPDATE payment_attempts SET currency = 'VND' WHERE currency <> 'VND';
DELETE FROM payment_account_status WHERE status NOT IN ('active', 'restricted', 'suspended', 'banned', 'deleted');
DELETE FROM reconciliation_items WHERE resolved_at IS NULL AND rule NOT IN ('order_payment', 'payment_order', 'settlement_entry', 'cod_share', 'undo_booking',
    'undo_transfer', 'undo_batch', 'order_zero', 'ledger_batch', 'released_order', 'payout_entry', 'adjustment_entry', 'seller_debt',
    'erased_wallet', 'cash_debt');
DELETE FROM reconciliation_amounts WHERE rule NOT IN ('order_payment', 'payment_order', 'settlement_entry', 'cod_share', 'undo_booking',
    'undo_transfer', 'undo_batch', 'order_zero', 'ledger_batch', 'released_order', 'payout_entry', 'adjustment_entry', 'seller_debt',
    'erased_wallet', 'cash_debt');

ALTER TABLE payout_requests
    ADD CONSTRAINT payout_requests_account_check CHECK ((account_number = '' AND account_name = '')
        OR (account_number ~ '^[0-9]{6,19}$' AND account_name <> ''
            AND account_name !~ '[a-z\u00C0-\u024F\u0300-\u036F\u1E00-\u1EFF]' AND account_name !~ '^ | $|  |[\t\r\n]')),
    ADD CONSTRAINT payout_requests_bank_code_check CHECK (bank_code IN ('ACB', 'BIDV', 'CTG', 'MB', 'STB', 'TCB', 'TPB', 'VBA', 'VCB', 'VPB')),
    ADD CONSTRAINT payout_requests_failure_words_check CHECK (failure IN
        ('', 'account_not_found', 'account_closed', 'name_mismatch', 'bank_refused', 'not_sent', 'returned_by_bank')),
    ADD CONSTRAINT payout_requests_reject_words_check CHECK (reject_reason IN
        ('', 'wrong_account', 'not_covered', 'under_review', 'on_request', 'other'));

ALTER TABLE provider_refunds ADD COLUMN by_hand_reason TEXT NOT NULL DEFAULT '';
UPDATE provider_refunds SET by_hand_reason = 'other', note = CASE WHEN note = '' THEN '-' ELSE note END,
    bank_reference = coalesce(nullif(left(upper(regexp_replace(bank_reference, '[^0-9A-Za-z]', '', 'g')), 64), ''), 'UNKNOWN')
    WHERE paid_by_hand;
UPDATE provider_refunds SET bank_reference = left(upper(regexp_replace(bank_reference, '[^0-9A-Za-z]', '', 'g')), 64)
    WHERE NOT paid_by_hand AND bank_reference <> '';
UPDATE provider_refunds p SET bank_reference = left(p.bank_reference, 55) || 'DUP' || d.n
    FROM (SELECT id, row_number() OVER (PARTITION BY bank_reference ORDER BY created_at, id) AS n
          FROM provider_refunds WHERE bank_reference <> '') d
    WHERE p.id = d.id AND d.n > 1;
CREATE UNIQUE INDEX provider_refunds_bank_reference_uidx ON provider_refunds (bank_reference) WHERE bank_reference <> '';
ALTER TABLE provider_refunds
    ADD CONSTRAINT provider_refunds_bank_reference_form_check CHECK (bank_reference ~ '^[A-Z0-9]{0,64}$'),
    ADD CONSTRAINT provider_refunds_by_hand_reason_check CHECK (by_hand_reason IN
        ('', 'provider_rejected', 'provider_expired', 'account_closed', 'provider_outage', 'other')),
    ADD CONSTRAINT provider_refunds_reason_by_hand_check CHECK (paid_by_hand = (by_hand_reason <> '')),
    ADD CONSTRAINT provider_refunds_other_note_check CHECK (by_hand_reason <> 'other' OR note <> ''),
    ADD CONSTRAINT provider_refunds_provider_check CHECK (provider IN ('mock'));

ALTER TABLE provider_receipts ADD CONSTRAINT provider_receipts_provider_check CHECK (provider IN ('mock'));
ALTER TABLE unmatched_money ADD CONSTRAINT unmatched_money_provider_check CHECK (provider IN ('mock'));
ALTER TABLE payment_attempts
    ADD CONSTRAINT payment_attempts_provider_check CHECK (provider IN ('mock')),
    ADD CONSTRAINT payment_attempts_currency_check CHECK (currency IN ('VND')),
    ADD CONSTRAINT payment_attempts_method_check CHECK (method IN (0, 1, 2, 3, 4, 5));
ALTER TABLE payment_transactions
    ADD CONSTRAINT payment_transactions_currency_check CHECK (currency IN ('VND')),
    ADD CONSTRAINT payment_transactions_method_check CHECK (method IN (0, 1, 2, 3, 4, 5)),
    ADD CONSTRAINT payment_transactions_status_check CHECK (status IN (1, 2, 3, 4, 5, 6));
ALTER TABLE payment_account_status ADD CONSTRAINT payment_account_status_status_check
    CHECK (status IN ('active', 'restricted', 'suspended', 'banned', 'deleted'));
ALTER TABLE reconciliation_items ADD CONSTRAINT reconciliation_items_rule_check CHECK (rule IN ('order_payment', 'payment_order',
    'settlement_entry', 'cod_share', 'undo_booking', 'undo_transfer', 'undo_batch', 'order_zero', 'ledger_batch', 'released_order',
    'payout_entry', 'adjustment_entry', 'seller_debt', 'erased_wallet', 'cash_debt')) NOT VALID;
ALTER TABLE reconciliation_amounts ADD CONSTRAINT reconciliation_amounts_rule_check CHECK (rule IN ('order_payment', 'payment_order',
    'settlement_entry', 'cod_share', 'undo_booking', 'undo_transfer', 'undo_batch', 'order_zero', 'ledger_batch', 'released_order',
    'payout_entry', 'adjustment_entry', 'seller_debt', 'erased_wallet', 'cash_debt'));
ALTER TABLE wallet_adjustments ADD CONSTRAINT wallet_adjustments_rule_check CHECK (reconciliation_rule IN ('order_payment', 'payment_order',
    'settlement_entry', 'cod_share', 'undo_booking', 'undo_transfer', 'undo_batch', 'order_zero', 'ledger_batch', 'released_order',
    'payout_entry', 'adjustment_entry', 'seller_debt', 'erased_wallet', 'cash_debt'));
ALTER TABLE wallet_adjustment_items ADD CONSTRAINT wallet_adjustment_items_rule_check CHECK (rule IN ('order_payment', 'payment_order',
    'settlement_entry', 'cod_share', 'undo_booking', 'undo_transfer', 'undo_batch', 'order_zero', 'ledger_batch', 'released_order',
    'payout_entry', 'adjustment_entry', 'seller_debt', 'erased_wallet', 'cash_debt'));
