ALTER TABLE provider_refunds DROP CONSTRAINT provider_refunds_other_note_check;
UPDATE provider_refunds SET note = '-' WHERE note_erased AND note = '';
ALTER TABLE provider_refunds DROP COLUMN note_erased,
    ADD CONSTRAINT provider_refunds_other_note_check CHECK (by_hand_reason <> 'other' OR note <> '');
