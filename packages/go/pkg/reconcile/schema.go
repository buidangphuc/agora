package reconcile

// Schema creates the two tables of a Job. A unit copies it into a migration.
const Schema = `CREATE TABLE reconciliation_items (
    rule        TEXT NOT NULL,
    subject_id  TEXT NOT NULL,
    ours        TEXT NOT NULL,
    theirs      TEXT NOT NULL,
    first_seen  TIMESTAMPTZ NOT NULL,
    last_seen   TIMESTAMPTZ NOT NULL,
    resolved_at TIMESTAMPTZ,
    PRIMARY KEY (rule, subject_id)
);

CREATE INDEX reconciliation_items_unresolved_idx ON reconciliation_items (rule) WHERE resolved_at IS NULL;

CREATE TABLE reconciliation_runs (
    id           BIGSERIAL PRIMARY KEY,
    period_from  TIMESTAMPTZ NOT NULL,
    period_to    TIMESTAMPTZ NOT NULL,
    nightly      BOOLEAN NOT NULL,
    succeeded_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX reconciliation_runs_nightly_idx ON reconciliation_runs (succeeded_at) WHERE nightly;
`
