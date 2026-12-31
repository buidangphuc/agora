ALTER TABLE provider_refunds
    ADD CONSTRAINT provider_refunds_by_hand_check CHECK (NOT paid_by_hand OR bank_reference <> '') NOT VALID;
