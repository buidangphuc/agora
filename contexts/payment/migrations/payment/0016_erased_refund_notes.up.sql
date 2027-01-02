ALTER TABLE provider_refunds ADD COLUMN note_erased BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE provider_refunds
    DROP CONSTRAINT provider_refunds_other_note_check,
    ADD CONSTRAINT provider_refunds_other_note_check CHECK (by_hand_reason <> 'other' OR note <> '' OR note_erased);
