ALTER TABLE shops
    DROP CONSTRAINT shops_ward_code_check,
    DROP CONSTRAINT shops_suspend_note_check,
    DROP CONSTRAINT shops_suspension_has_code_check,
    DROP COLUMN suspend_reason_code;
