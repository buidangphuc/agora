DROP INDEX uq_disputes_open_return;
ALTER TABLE disputes
    DROP CONSTRAINT disputes_award_check,
    DROP CONSTRAINT disputes_return_check,
    DROP COLUMN version,
    DROP COLUMN award_fixed,
    DROP COLUMN award_limit,
    DROP COLUMN awarded_value,
    ALTER COLUMN return_id SET DEFAULT '';
CREATE UNIQUE INDEX uq_disputes_open_return ON disputes (return_id)
    WHERE return_id <> '' AND status IN ('OPEN', 'INVESTIGATING');
