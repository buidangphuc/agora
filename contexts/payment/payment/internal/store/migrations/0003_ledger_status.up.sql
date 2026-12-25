ALTER TABLE wallet_ledger ADD CONSTRAINT wallet_ledger_status_chk CHECK (status IN ('PENDING', 'COMPLETED', 'REJECTED'));
