ALTER TABLE provider_refunds
    DROP COLUMN bank_reference;
DROP TABLE payment_undos;
DROP TABLE ledger_entries;
DROP FUNCTION ledger_batch_is_balanced();
DROP TABLE ledger_batches;
