package outbox

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/propagation"

	"github.com/buidangphuc/agora/packages/go/pkg/reqctx"
)

// ErrNotFound is returned when a mark targets a row that does not exist.
var ErrNotFound = errors.New("outbox row not found")

var tableRe = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,40}$`)

func checkTable(table string) error {
	if !tableRe.MatchString(table) {
		return fmt.Errorf("outbox: invalid table name %q: want a lowercase identifier of at most 41 characters", table)
	}
	return nil
}

// ErrEmptyEventID is returned by EnqueueTx for a Row without an EventID. The
// event id is the idempotency key, so an empty one would be silently dropped.
var ErrEmptyEventID = errors.New("outbox: empty event id")

// Row is one event to enqueue. Payload is published verbatim, keyed by AggregateID.
type Row struct {
	EventID       string
	AggregateType string
	AggregateID   string
	EventType     string
	Payload       []byte
	// RequestID is published as the x-request-id header. When empty, EnqueueTx
	// takes it from the context (reqctx.RequestID).
	RequestID string
	// Topic overrides the relayer's default topic for this row. Empty means the
	// relayer's Topic.
	Topic string
}

// Store reads and writes one outbox table.
type Store struct {
	pool  *pgxpool.Pool
	table string
}

// NewStore returns a store over an existing table with the SchemaSQL columns.
// It returns an error when pool is nil or table is not a lowercase identifier
// (at most 41 characters), because the name is placed into SQL.
func NewStore(pool *pgxpool.Pool, table string) (*Store, error) {
	if err := checkTable(table); err != nil {
		return nil, err
	}
	if pool == nil {
		return nil, errors.New("outbox: nil pool")
	}
	return &Store{pool: pool, table: table}, nil
}

// EnqueueTx inserts a pending row inside tx, so it commits or rolls back with the
// caller's business write. Enqueuing an event id that already exists is a no-op,
// so a retried business write neither fails nor duplicates the event. An empty
// EventID is rejected with ErrEmptyEventID.
//
// The W3C traceparent of ctx is stored with the row and republished as a
// header, so the consumer's trace continues the producer's. An empty
// Row.RequestID defaults to the request id in ctx.
func (s *Store) EnqueueTx(ctx context.Context, tx pgx.Tx, r Row) error {
	if r.EventID == "" {
		return ErrEmptyEventID
	}
	if r.RequestID == "" {
		r.RequestID = reqctx.RequestID(ctx)
	}
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	q := `INSERT INTO ` + s.table + `
		(event_id, aggregate_type, aggregate_id, event_type, payload, topic, request_id, traceparent, status, attempts, available_at, created_at)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, NULLIF($8, ''), 'pending', 0, now(), now())
		ON CONFLICT (event_id) DO NOTHING`
	if _, err := tx.Exec(ctx, q, r.EventID, r.AggregateType, r.AggregateID, r.EventType, r.Payload, r.Topic, r.RequestID, carrier.Get("traceparent")); err != nil {
		return fmt.Errorf("enqueue outbox event %q: %w", r.EventID, err)
	}
	return nil
}

// Purge deletes published rows older than olderThan and returns how many it
// removed. Pending and parked rows are never deleted. Run it periodically; the
// table otherwise grows without bound.
func (s *Store) Purge(ctx context.Context, olderThan time.Duration) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM `+s.table+`
		WHERE status = 'published' AND published_at < now() - ($1 * interval '1 second')`, olderThan.Seconds())
	if err != nil {
		return 0, fmt.Errorf("purge outbox: %w", err)
	}
	return tag.RowsAffected(), nil
}

// release ends the lease on rows that were claimed but not attempted, so the
// next pass can take them at once instead of after the lease expires.
func (s *Store) release(ctx context.Context, eventIDs []string) error {
	if len(eventIDs) == 0 {
		return nil
	}
	if _, err := s.pool.Exec(ctx, `UPDATE `+s.table+` SET locked_until = NULL WHERE event_id = ANY($1) AND status = 'pending'`, eventIDs); err != nil {
		return fmt.Errorf("release outbox rows: %w", err)
	}
	return nil
}

// deferRows ends the lease on rows that were claimed but cannot be attempted
// and holds them back until at, without counting an attempt.
func (s *Store) deferRows(ctx context.Context, eventIDs []string, at time.Time) error {
	if len(eventIDs) == 0 {
		return nil
	}
	if _, err := s.pool.Exec(ctx, `UPDATE `+s.table+` SET locked_until = NULL, available_at = $2 WHERE event_id = ANY($1) AND status = 'pending'`, eventIDs, at); err != nil {
		return fmt.Errorf("defer outbox rows: %w", err)
	}
	return nil
}

func (s *Store) markPublished(ctx context.Context, eventID string) error {
	q := `UPDATE ` + s.table + `
		SET status = 'published', published_at = now(), locked_until = NULL, error = NULL
		WHERE event_id = $1`
	tag, err := s.pool.Exec(ctx, q, eventID)
	if err != nil {
		return fmt.Errorf("mark outbox %q published: %w", eventID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// markFailed records a failed publish: attempts+1, the error and the lease
// released. With a non-nil availableAt the row stays pending behind that
// backoff gate; with nil it is parked as failed.
func (s *Store) markFailed(ctx context.Context, eventID, reason string, availableAt *time.Time) error {
	var q string
	args := []any{eventID, reason}
	if availableAt != nil {
		q = `UPDATE ` + s.table + `
			SET status = 'pending', attempts = attempts + 1, error = $2, available_at = $3, locked_until = NULL
			WHERE event_id = $1`
		args = append(args, *availableAt)
	} else {
		q = `UPDATE ` + s.table + `
			SET status = 'failed', attempts = attempts + 1, error = $2, locked_until = NULL
			WHERE event_id = $1`
	}
	tag, err := s.pool.Exec(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("mark outbox %q failed: %w", eventID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Stats is a snapshot of the unpublished rows of a table.
type Stats struct {
	// Pending counts rows waiting to be published, including those in BackingOff.
	Pending int64
	// BackingOff counts pending rows waiting out a retry delay.
	BackingOff int64
	// Parked counts rows parked as failed by a permanent record error.
	Parked int64
}

// Blocked is the number of aggregates held back by a row that cannot go out
// now: a parked row or a row backing off is always the head of its aggregate.
func (s Stats) Blocked() int64 { return s.BackingOff + s.Parked }

// Stats counts the unpublished rows. Export Parked as a gauge and alert on it:
// a parked row blocks its aggregate until Requeue or RequeueParked. It reads every unpublished
// row, so call it on a metrics interval, not per request.
func (s *Store) Stats(ctx context.Context) (Stats, error) {
	var st Stats
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE status = 'pending'),
		       count(*) FILTER (WHERE status = 'pending' AND available_at > now()),
		       count(*) FILTER (WHERE status = 'failed')
		FROM `+s.table+` WHERE status <> 'published'`).Scan(&st.Pending, &st.BackingOff, &st.Parked)
	if err != nil {
		return Stats{}, fmt.Errorf("outbox stats: %w", err)
	}
	return st, nil
}

// Requeue puts a parked or backing-off row back in line at once: status
// pending, attempts reset to 0, no delay, no lease, error cleared. Its aggregate
// resumes from this row. It returns ErrNotFound when the row does not exist or
// is already published (a published row is never sent again).
func (s *Store) Requeue(ctx context.Context, eventID string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE `+s.table+`
		SET status = 'pending', attempts = 0, available_at = now(), locked_until = NULL, error = NULL
		WHERE event_id = $1 AND status <> 'published'`, eventID)
	if err != nil {
		return fmt.Errorf("requeue outbox %q: %w", eventID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RequeueFilter selects the parked rows ListParked and CountParked read and
// RequeueParked puts back in line. Every field narrows the selection; the zero
// filter selects every parked row.
type RequeueFilter struct {
	// EventID matches the row of one event.
	EventID string
	// Topic matches the row's own Row.Topic exactly. Rows that publish to the
	// relayer's default topic have none, so select them by ErrorContains.
	Topic string
	// ErrorContains matches rows whose recorded publish error contains this
	// text, case-sensitively.
	ErrorContains string
}

const parkedWhere = `
		WHERE status = 'failed'
		  AND ($1 = '' OR event_id = $1)
		  AND ($2 = '' OR topic = $2)
		  AND ($3 = '' OR strpos(COALESCE(error, ''), $3) > 0)`

func (f RequeueFilter) args() []any { return []any{f.EventID, f.Topic, f.ErrorContains} }

// ParkedRow describes a parked row to an operator. It leaves out the payload
// and the aggregate id, which can name a person.
type ParkedRow struct {
	EventID string `json:"event_id"`
	// Topic is empty for a row that publishes to the relayer's default topic.
	Topic     string    `json:"topic"`
	EventType string    `json:"event_type"`
	Attempts  int       `json:"attempts"`
	Error     string    `json:"error"`
	CreatedAt time.Time `json:"created_at"`
}

// ListParked returns at most limit parked rows that match the filter, oldest
// first. It changes nothing. Limit must be positive.
func (s *Store) ListParked(ctx context.Context, f RequeueFilter, limit int) ([]ParkedRow, error) {
	if limit < 1 {
		return nil, fmt.Errorf("outbox: limit must be positive, got %d", limit)
	}
	rows, err := s.pool.Query(ctx, `SELECT event_id, COALESCE(topic, ''), event_type, attempts, COALESCE(error, ''), created_at
		FROM `+s.table+parkedWhere+` ORDER BY seq LIMIT $4`, append(f.args(), limit)...)
	if err != nil {
		return nil, fmt.Errorf("list parked outbox rows: %w", err)
	}
	parked, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ParkedRow])
	if err != nil {
		return nil, fmt.Errorf("list parked outbox rows: %w", err)
	}
	return parked, nil
}

// CountParked returns the number of parked rows that match the filter.
func (s *Store) CountParked(ctx context.Context, f RequeueFilter) (int64, error) {
	var n int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM `+s.table+parkedWhere, f.args()...).Scan(&n); err != nil {
		return 0, fmt.Errorf("count parked outbox rows: %w", err)
	}
	return n, nil
}

// RequeueParked requeues every parked (failed) row that matches the filter, as
// Requeue does for one row: status pending, attempts reset to 0, no delay, no
// lease, error cleared. Published rows and rows that are only backing off are
// left alone. It returns the number of rows requeued. Use it after fixing the
// cause of a parked burst, for example to put back every row that a broker size
// limit rejected.
func (s *Store) RequeueParked(ctx context.Context, f RequeueFilter) (int64, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE `+s.table+`
		SET status = 'pending', attempts = 0, available_at = now(), locked_until = NULL, error = NULL`+parkedWhere, f.args()...)
	if err != nil {
		return 0, fmt.Errorf("requeue parked outbox rows: %w", err)
	}
	return tag.RowsAffected(), nil
}
