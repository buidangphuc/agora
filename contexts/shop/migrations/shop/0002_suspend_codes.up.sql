ALTER TABLE shops ADD COLUMN suspend_reason_code TEXT NOT NULL DEFAULT '';

UPDATE shops SET suspend_reason_code = 'other',
    suspend_reason = CASE WHEN suspend_reason = '' THEN 'Không ghi lý do' ELSE suspend_reason END
    WHERE suspended;
UPDATE shops SET suspend_reason = '' WHERE NOT suspended;
UPDATE shops SET ward_code = lpad(left(regexp_replace(ward_code, '[^0-9]', '', 'g'), 5), 5, '0')
    WHERE ward_code !~ '^[0-9]{5}$';

ALTER TABLE shops
    ADD CONSTRAINT shops_suspend_reason_code_check CHECK (suspend_reason_code IN ('', 'prohibited_goods', 'counterfeit', 'fraud', 'undelivered_orders', 'complaints', 'identity_unverified', 'other')),
    ADD CONSTRAINT shops_suspension_has_code_check CHECK (suspended = (suspend_reason_code <> '')),
    ADD CONSTRAINT shops_suspend_note_check CHECK (suspend_reason_code <> 'other' OR suspend_reason <> ''),
    ADD CONSTRAINT shops_ward_code_check CHECK (ward_code ~ '^[0-9]{5}$');
