DELETE FROM disputes WHERE return_id = '' OR status IN ('OPEN', 'INVESTIGATING');
DROP INDEX uq_disputes_open_return;
ALTER TABLE disputes
    ALTER COLUMN return_id DROP DEFAULT,
    ADD COLUMN awarded_value BIGINT  NOT NULL DEFAULT 0,
    ADD COLUMN award_limit   BIGINT  NOT NULL DEFAULT 0,
    ADD COLUMN award_fixed   BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN version       INT     NOT NULL DEFAULT 1,
    ADD CONSTRAINT disputes_return_check CHECK (return_id <> ''),
    ADD CONSTRAINT disputes_award_check CHECK (awarded_value BETWEEN 0 AND award_limit AND (awarded_value = 0 OR ruling = 1));
ALTER TABLE disputes ALTER COLUMN award_limit DROP DEFAULT;
CREATE UNIQUE INDEX uq_disputes_open_return ON disputes (return_id) WHERE status IN ('OPEN', 'INVESTIGATING');
