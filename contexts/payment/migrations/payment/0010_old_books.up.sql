UPDATE reconciliation_items SET resolved_at = now() WHERE resolved_at IS NULL AND rule IN ('return_refund', 'refund_entry');
ALTER TABLE payout_requests DROP COLUMN ledger_entry_id;
DROP TABLE wallet_ledger;
DROP TABLE cod_share_reversals;
DROP TABLE payment_refunds;
DROP TABLE wallet_transactions;
DROP TABLE seller_wallets;
