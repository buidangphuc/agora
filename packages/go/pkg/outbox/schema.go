package outbox

import (
	"fmt"
	"strings"
)

// SchemaSQL returns the statements that create an outbox table, for a service
// that has none yet. It returns an error on an invalid table name.
//
// The statements are idempotent, but they only create: on a table made by an
// SDK older than v1 the index on the new seq column fails, because that column
// does not exist, and the table is untouched. Upgrade such a table with
// UpgradeSQL, or by hand with the steps below, which keep the existing events
// in their old order and take no long lock. Stop the v0 relayers (or let them
// drain the pending rows) before switching to v1: a v0 relayer ignores seq.
// Purge published rows first (Store.Purge): they need no ordered numbers, and
// every Backfill batch sorts all rows that are still unnumbered.
//
//  1. Add the columns and the sequence (instant, no rewrite):
//
//     ALTER TABLE <table> ADD COLUMN IF NOT EXISTS topic       TEXT;
//     ALTER TABLE <table> ADD COLUMN IF NOT EXISTS traceparent TEXT;
//     ALTER TABLE <table> ADD COLUMN IF NOT EXISTS seq         BIGINT;
//     CREATE SEQUENCE IF NOT EXISTS <table>_seq_seq OWNED BY <table>.seq;
//
//  2. Number the existing rows by (created_at, event_id), in batches of 10000,
//     and repeat the statement until updated is 0. Each batch takes its numbers
//     from the sequence in that order and locks its rows, so concurrent runs
//     cannot number a row twice or out of order:
//
//     WITH b AS MATERIALIZED (SELECT event_id, nextval('<table>_seq_seq') AS n FROM
//     (SELECT event_id FROM <table> WHERE seq IS NULL ORDER BY created_at, event_id LIMIT 10000 FOR UPDATE) x),
//     u AS (UPDATE <table> t SET seq = b.n FROM b WHERE t.event_id = b.event_id AND t.seq IS NULL RETURNING 1)
//     SELECT count(*) AS updated FROM u;
//
//  3. Switch, in one transaction. It blocks writers to the table briefly, numbers
//     the rows a v0 writer inserted since the last batch the same way, and
//     gives new rows a number. After it commits no row is left without a seq:
//
//     BEGIN;
//     LOCK TABLE <table> IN SHARE ROW EXCLUSIVE MODE;
//     WITH b AS MATERIALIZED (SELECT event_id, nextval('<table>_seq_seq') AS n FROM
//     (SELECT event_id FROM <table> WHERE seq IS NULL ORDER BY created_at, event_id) x)
//     UPDATE <table> t SET seq = b.n FROM b WHERE t.event_id = b.event_id;
//     ALTER TABLE <table> ALTER COLUMN seq SET DEFAULT nextval('<table>_seq_seq');
//     COMMIT;
//
//  4. Make seq NOT NULL without a long ACCESS EXCLUSIVE scan. The first
//     statement lets a run that was interrupted start over:
//
//     ALTER TABLE <table> DROP CONSTRAINT IF EXISTS <table>_seq_nn;
//     ALTER TABLE <table> ADD CONSTRAINT <table>_seq_nn CHECK (seq IS NOT NULL) NOT VALID;
//     ALTER TABLE <table> VALIDATE CONSTRAINT <table>_seq_nn;
//     ALTER TABLE <table> ALTER COLUMN seq SET NOT NULL;
//     ALTER TABLE <table> DROP CONSTRAINT <table>_seq_nn;
//
//  5. Build the indexes and drop the unused v0 one. CREATE INDEX CONCURRENTLY
//     cannot run in a transaction; if one fails, DROP the invalid index and
//     run it again:
//
//     CREATE INDEX CONCURRENTLY IF NOT EXISTS <table>_status_idx ON <table> (status);
//     CREATE INDEX CONCURRENTLY IF NOT EXISTS <table>_agg_idx ON <table> (aggregate_type, aggregate_id, seq) WHERE status <> 'published';
//     CREATE INDEX CONCURRENTLY IF NOT EXISTS <table>_pending_idx ON <table> (seq) WHERE status = 'pending';
//     DROP INDEX CONCURRENTLY IF EXISTS <table>_claim_idx;
//
// seq orders events: created_at is the transaction start, so events enqueued in
// one transaction tie on it. The old principal column is no longer written and
// may stay or be dropped. Rows a v0 relayer parked as failed block their
// aggregates under v1: requeue or delete them before deploying v1
// (Store.RequeueParked).
func SchemaSQL(table string) (string, error) {
	if err := checkTable(table); err != nil {
		return "", err
	}
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %[1]s (
    event_id       TEXT PRIMARY KEY,
    aggregate_type TEXT        NOT NULL,
    aggregate_id   TEXT        NOT NULL,
    event_type     TEXT        NOT NULL,
    payload        BYTEA       NOT NULL,
    topic          TEXT,
    request_id     TEXT        NOT NULL DEFAULT '',
    traceparent    TEXT,
    seq            BIGSERIAL,
    status         TEXT        NOT NULL DEFAULT 'pending',
    attempts       INT         NOT NULL DEFAULT 0,
    available_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    locked_until   TIMESTAMPTZ,
    published_at   TIMESTAMPTZ,
    error          TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE %[1]s ADD COLUMN IF NOT EXISTS topic       TEXT;
ALTER TABLE %[1]s ADD COLUMN IF NOT EXISTS traceparent TEXT;
CREATE INDEX IF NOT EXISTS %[1]s_status_idx ON %[1]s (status);
CREATE INDEX IF NOT EXISTS %[1]s_agg_idx ON %[1]s (aggregate_type, aggregate_id, seq) WHERE status <> 'published';
CREATE INDEX IF NOT EXISTS %[1]s_pending_idx ON %[1]s (seq) WHERE status = 'pending';
`, table), nil
}

// Upgrade is the migration of a table created by an SDK older than v1, as
// ordered steps. UpgradeSQL documents them; the SchemaSQL godoc explains each.
// Stop the v0 relayers first, Purge published rows, then run:
//
//	Prepare, each statement on its own;
//	Backfill until its first result column (updated) is 0;
//	Switch, all statements in one transaction;
//	Finish, each statement on its own (the index statements cannot run inside
//	a transaction).
//
// Do not run Backfill after Switch: no row is left without a seq by then.
type Upgrade struct {
	// Prepare adds the columns and the sequence.
	Prepare []string
	// Backfill numbers one batch of rows, oldest first, from the sequence and
	// returns "updated" rows in its single result row; run it until updated is 0.
	// Concurrent runs are safe: each batch locks its rows.
	Backfill string
	// Switch locks the table against writers, numbers every row that is still
	// without a seq, and gives new rows a number by default. Run its statements
	// in one transaction.
	Switch []string
	// Finish makes seq NOT NULL, creates the indexes and drops claim_idx. It can
	// be run again after an interruption.
	Finish []string
}

// UpgradeSQL returns the v0 to v1 migration steps of SchemaSQL for table.
func UpgradeSQL(table string) (Upgrade, error) {
	if err := checkTable(table); err != nil {
		return Upgrade{}, err
	}
	f := func(s string) string { return strings.ReplaceAll(s, "<table>", table) }
	return Upgrade{
		Prepare: []string{
			f(`ALTER TABLE <table> ADD COLUMN IF NOT EXISTS topic       TEXT`),
			f(`ALTER TABLE <table> ADD COLUMN IF NOT EXISTS traceparent TEXT`),
			f(`ALTER TABLE <table> ADD COLUMN IF NOT EXISTS seq         BIGINT`),
			f(`CREATE SEQUENCE IF NOT EXISTS <table>_seq_seq OWNED BY <table>.seq`),
		},
		Backfill: f(`WITH b AS MATERIALIZED (SELECT event_id, nextval('<table>_seq_seq') AS n FROM
  (SELECT event_id FROM <table> WHERE seq IS NULL ORDER BY created_at, event_id LIMIT 10000 FOR UPDATE) x),
u AS (UPDATE <table> t SET seq = b.n FROM b WHERE t.event_id = b.event_id AND t.seq IS NULL RETURNING 1)
SELECT count(*) AS updated FROM u`),
		Switch: []string{
			f(`LOCK TABLE <table> IN SHARE ROW EXCLUSIVE MODE`),
			f(`WITH b AS MATERIALIZED (SELECT event_id, nextval('<table>_seq_seq') AS n FROM
  (SELECT event_id FROM <table> WHERE seq IS NULL ORDER BY created_at, event_id) x)
UPDATE <table> t SET seq = b.n FROM b WHERE t.event_id = b.event_id`),
			f(`ALTER TABLE <table> ALTER COLUMN seq SET DEFAULT nextval('<table>_seq_seq')`),
		},
		Finish: []string{
			f(`ALTER TABLE <table> DROP CONSTRAINT IF EXISTS <table>_seq_nn`),
			f(`ALTER TABLE <table> ADD CONSTRAINT <table>_seq_nn CHECK (seq IS NOT NULL) NOT VALID`),
			f(`ALTER TABLE <table> VALIDATE CONSTRAINT <table>_seq_nn`),
			f(`ALTER TABLE <table> ALTER COLUMN seq SET NOT NULL`),
			f(`ALTER TABLE <table> DROP CONSTRAINT <table>_seq_nn`),
			f(`CREATE INDEX CONCURRENTLY IF NOT EXISTS <table>_status_idx ON <table> (status)`),
			f(`CREATE INDEX CONCURRENTLY IF NOT EXISTS <table>_agg_idx ON <table> (aggregate_type, aggregate_id, seq) WHERE status <> 'published'`),
			f(`CREATE INDEX CONCURRENTLY IF NOT EXISTS <table>_pending_idx ON <table> (seq) WHERE status = 'pending'`),
			f(`DROP INDEX CONCURRENTLY IF EXISTS <table>_claim_idx`),
		},
	}, nil
}
