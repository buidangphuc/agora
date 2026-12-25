// Package reconcile runs a nightly comparison of what two services store and
// keeps the differences in the caller's database (see Schema). It reports and
// never repairs. A difference is open only when two runs at least
// ConfirmAfter apart saw it, so an event that is still on its way is not
// reported; a run that no longer finds an item closes it.
package reconcile

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/buidangphuc/agora/packages/go/pkg/vntime"
)

const (
	// TickInterval is how often a service calls Tick.
	TickInterval = 5 * time.Minute
	// ConfirmAfter is the distance of the two runs that make a difference open.
	ConfirmAfter = 15 * time.Minute

	nightlyAt     = 2*time.Hour + 30*time.Minute
	nightlyPeriod = 3 * 24 * time.Hour
)

// ErrBusy is returned by Run while another process runs the check.
var ErrBusy = errors.New("reconcile: another run is in progress")

// Subject names what a rule was applied to.
type Subject struct {
	Rule string
	ID   string
}

// Difference is a Subject whose two sides disagree.
type Difference struct {
	Subject
	Ours   string
	Theirs string
}

// Period is [From, To).
type Period struct {
	From time.Time
	To   time.Time
}

// Check compares everything that changed in p and every subject in open. A
// subject in open that it does not return is taken as repaired, so it must
// fail when it could not look at all of them.
type Check func(ctx context.Context, p Period, open []Subject) ([]Difference, error)

type Options struct {
	Pool   *pgxpool.Pool
	Rules  []string
	Check  Check
	Logger *slog.Logger
	Now    func() time.Time
}

type Job struct {
	pool   *pgxpool.Pool
	rules  []string
	check  Check
	logger *slog.Logger
	now    func() time.Time
}

func New(o Options) (*Job, error) {
	if o.Pool == nil || o.Check == nil || len(o.Rules) == 0 {
		return nil, errors.New("reconcile: Pool, Check and Rules are required")
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Job{pool: o.Pool, rules: o.Rules, check: o.Check, logger: o.Logger, now: o.Now}, nil
}

// Tick runs the check when it is due: once after 02:30 Vietnam time, and again
// when a first sighting is ConfirmAfter old. It does nothing while another
// replica runs.
func (j *Job) Tick(ctx context.Context) error {
	err := j.locked(ctx, func(ctx context.Context) error {
		now := j.now()
		due, err := j.due(ctx, now)
		if err != nil || !due {
			return err
		}
		_, err = j.run(ctx, Period{From: now.Add(-nightlyPeriod), To: now}, now, true)
		return err
	})
	if errors.Is(err, ErrBusy) {
		return nil
	}
	return err
}

// Run checks p at once and returns every difference it saw, confirmed or not.
// It does not count as the nightly run.
func (j *Job) Run(ctx context.Context, p Period) ([]Difference, error) {
	var found []Difference
	err := j.locked(ctx, func(ctx context.Context) error {
		var err error
		found, err = j.run(ctx, p, j.now(), false)
		return err
	})
	return found, err
}

// Open returns the items that two runs saw and none closed since.
func (j *Job) Open(ctx context.Context) ([]Subject, error) {
	return j.subjects(ctx, `SELECT rule, subject_id FROM reconciliation_items
		WHERE resolved_at IS NULL AND last_seen >= first_seen + $1::interval ORDER BY rule, subject_id`, ConfirmAfter)
}

func (j *Job) subjects(ctx context.Context, sql string, args ...any) ([]Subject, error) {
	rows, err := j.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("reconcile: read items: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Subject])
	if err != nil {
		return nil, fmt.Errorf("reconcile: read items: %w", err)
	}
	return items, nil
}

func (j *Job) locked(ctx context.Context, fn func(context.Context) error) error {
	conn, err := j.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("reconcile: acquire: %w", err)
	}
	defer conn.Release()
	var got bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended(current_schema() || ':reconciliation', 0))`).Scan(&got); err != nil {
		return fmt.Errorf("reconcile: lock: %w", err)
	}
	if !got {
		return ErrBusy
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, err := conn.Exec(ctx, `SELECT pg_advisory_unlock(hashtextextended(current_schema() || ':reconciliation', 0))`); err != nil {
			_ = conn.Conn().Close(ctx)
		}
	}()
	return fn(ctx)
}

func lastSlot(now time.Time) time.Time {
	slot := vntime.Day(now).Add(-vntime.Offset + nightlyAt)
	if slot.After(now) {
		slot = slot.Add(-24 * time.Hour)
	}
	return slot
}

func (j *Job) due(ctx context.Context, now time.Time) (bool, error) {
	var due bool
	err := j.pool.QueryRow(ctx, `SELECT
		NOT EXISTS (SELECT 1 FROM reconciliation_runs WHERE nightly AND succeeded_at >= $1)
		OR EXISTS (SELECT 1 FROM reconciliation_items
			WHERE resolved_at IS NULL AND last_seen < first_seen + $3::interval AND first_seen <= $2::timestamptz - $3::interval)`,
		lastSlot(now), now, ConfirmAfter).Scan(&due)
	if err != nil {
		return false, fmt.Errorf("reconcile: due: %w", err)
	}
	return due, nil
}

func (j *Job) run(ctx context.Context, p Period, now time.Time, nightly bool) ([]Difference, error) {
	unresolved, err := j.subjects(ctx, `SELECT rule, subject_id FROM reconciliation_items WHERE resolved_at IS NULL ORDER BY rule, subject_id`)
	if err != nil {
		return nil, err
	}
	found, err := j.check(ctx, p, unresolved)
	if err != nil {
		return nil, fmt.Errorf("reconcile: check: %w", err)
	}
	found = unique(found)
	err = pgx.BeginFunc(ctx, j.pool, func(tx pgx.Tx) error {
		for _, d := range found {
			if _, err := tx.Exec(ctx, `INSERT INTO reconciliation_items AS i (rule, subject_id, ours, theirs, first_seen, last_seen)
				VALUES ($1, $2, $3, $4, $5, $5)
				ON CONFLICT (rule, subject_id) DO UPDATE SET ours = $3, theirs = $4, last_seen = $5, resolved_at = NULL,
					first_seen = CASE WHEN i.resolved_at IS NULL THEN i.first_seen ELSE $5 END`,
				d.Rule, d.ID, d.Ours, d.Theirs, now); err != nil {
				return fmt.Errorf("store item: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE reconciliation_items SET resolved_at = $1 WHERE resolved_at IS NULL AND last_seen <> $1`, now); err != nil {
			return fmt.Errorf("close items: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO reconciliation_runs (period_from, period_to, nightly, succeeded_at) VALUES ($1, $2, $3, $4)`,
			p.From, p.To, nightly, now); err != nil {
			return fmt.Errorf("record run: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reconcile: %w", err)
	}
	j.logger.InfoContext(ctx, "reconciliation finished", "nightly", nightly, "from", p.From, "to", p.To, "differences", len(found))
	return found, nil
}

func unique(ds []Difference) []Difference {
	seen := make(map[Subject]bool, len(ds))
	out := make([]Difference, 0, len(ds))
	for _, d := range ds {
		if !seen[d.Subject] {
			seen[d.Subject] = true
			out = append(out, d)
		}
	}
	return out
}

// RegisterMetrics registers the gauges reconciliation.open_items{rule} and
// reconciliation.last_success, the Unix time of the last nightly run (0 before
// the first). A database error is logged at Warn and skips that collection.
func (j *Job) RegisterMetrics(meter metric.Meter) (metric.Registration, error) {
	open, err := meter.Int64ObservableGauge("reconciliation.open_items", metric.WithUnit("{item}"),
		metric.WithDescription("Differences that two reconciliation runs saw, by rule"))
	if err != nil {
		return nil, err
	}
	last, err := meter.Int64ObservableGauge("reconciliation.last_success", metric.WithUnit("s"),
		metric.WithDescription("Unix time of the last successful nightly reconciliation"))
	if err != nil {
		return nil, err
	}
	return meter.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		items, err := j.Open(ctx)
		if err != nil {
			j.logger.WarnContext(ctx, "reconciliation gauges skipped", "err", err)
			return nil
		}
		var at int64
		if err := j.pool.QueryRow(ctx, `SELECT COALESCE(EXTRACT(EPOCH FROM MAX(succeeded_at)), 0)::BIGINT
			FROM reconciliation_runs WHERE nightly`).Scan(&at); err != nil {
			j.logger.WarnContext(ctx, "reconciliation gauges skipped", "err", err)
			return nil
		}
		counts := map[string]int64{}
		for _, it := range items {
			counts[it.Rule]++
		}
		for _, rule := range j.rules {
			o.ObserveInt64(open, counts[rule], metric.WithAttributes(attribute.String("rule", rule)))
		}
		o.ObserveInt64(last, at)
		return nil
	}, open, last)
}
