package outbox

import "fmt"

// SchemaSQL returns the statements that create an outbox table, for a service
// that has none yet. It returns an error on an invalid table name. The
// statements are idempotent.
//
// seq orders events: created_at is the transaction start, so events enqueued in
// one transaction tie on it.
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
CREATE INDEX IF NOT EXISTS %[1]s_status_idx ON %[1]s (status);
CREATE INDEX IF NOT EXISTS %[1]s_agg_idx ON %[1]s (aggregate_type, aggregate_id, seq) WHERE status <> 'published';
CREATE INDEX IF NOT EXISTS %[1]s_pending_idx ON %[1]s (seq) WHERE status = 'pending';
`, table), nil
}
