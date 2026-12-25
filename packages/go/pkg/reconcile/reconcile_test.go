package reconcile_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/buidangphuc/agora/packages/go/pkg/reconcile"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

var night = time.Date(2026, 1, 5, 19, 30, 0, 0, time.UTC)

type fixture struct {
	t     *testing.T
	pool  *pgxpool.Pool
	now   time.Time
	diffs []reconcile.Difference
	err   error
	calls atomic.Int32
	seen  []reconcile.Subject
	asked reconcile.Period
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), testkit.Schema(t, testkit.SharedPostgres(t)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(t.Context(), reconcile.Schema); err != nil {
		t.Fatal(err)
	}
	return &fixture{t: t, pool: pool, now: night}
}

func (f *fixture) check(_ context.Context, p reconcile.Period, open []reconcile.Subject) ([]reconcile.Difference, error) {
	f.calls.Add(1)
	f.asked, f.seen = p, open
	return f.diffs, f.err
}

func (f *fixture) job() *reconcile.Job {
	f.t.Helper()
	j, err := reconcile.New(reconcile.Options{
		Pool: f.pool, Rules: []string{"a", "b"}, Check: f.check,
		Logger: slog.New(slog.DiscardHandler), Now: func() time.Time { return f.now },
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return j
}

func (f *fixture) tick(j *reconcile.Job, after time.Duration) {
	f.t.Helper()
	f.now = f.now.Add(after)
	if err := j.Tick(f.t.Context()); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) open(j *reconcile.Job) []reconcile.Subject {
	f.t.Helper()
	items, err := j.Open(f.t.Context())
	if err != nil {
		f.t.Fatal(err)
	}
	return items
}

func (f *fixture) wantOpen(j *reconcile.Job, when string, want ...reconcile.Subject) {
	f.t.Helper()
	if got := f.open(j); !slices.Equal(got, want) {
		f.t.Fatalf("%s: open = %v, want %v", when, got, want)
	}
}

func diff(rule, id string) reconcile.Difference {
	return reconcile.Difference{Subject: reconcile.Subject{Rule: rule, ID: id}, Ours: "ours", Theirs: "theirs"}
}

func TestALateEventIsNotReported(t *testing.T) {
	f := newFixture(t)
	j := f.job()
	f.diffs = []reconcile.Difference{diff("a", "o1")}
	f.tick(j, 0)
	f.wantOpen(j, "after one run")
	f.diffs = nil
	f.tick(j, 15*time.Minute)
	f.wantOpen(j, "after the event arrived")
	if n := f.calls.Load(); n != 2 {
		t.Fatalf("%d checks, want 2: the first sighting starts a second run", n)
	}
	f.tick(j, 15*time.Minute)
	if n := f.calls.Load(); n != 2 {
		t.Fatalf("%d checks, want no third one", n)
	}
}

func TestADifferenceIsOpenAfterTheSecondRunAndClosedWhenItIsGone(t *testing.T) {
	f := newFixture(t)
	j := f.job()
	f.diffs = []reconcile.Difference{diff("a", "o1"), diff("a", "o1")}
	f.tick(j, 0)
	f.tick(j, 14*time.Minute)
	if n := f.calls.Load(); n != 1 {
		t.Fatalf("%d checks after 14 minutes, want 1", n)
	}
	f.tick(j, time.Minute)
	f.wantOpen(j, "after the second run", reconcile.Subject{Rule: "a", ID: "o1"})
	if want := []reconcile.Subject{{Rule: "a", ID: "o1"}}; !slices.Equal(f.seen, want) {
		t.Fatalf("the second run was asked about %v, want %v", f.seen, want)
	}
	f.diffs = nil
	f.tick(j, 24*time.Hour)
	f.wantOpen(j, "after the repair")
	f.diffs = []reconcile.Difference{diff("a", "o1")}
	f.tick(j, 24*time.Hour)
	f.wantOpen(j, "after it came back")
}

func TestTheJobRunsOnceANight(t *testing.T) {
	f := newFixture(t)
	j := f.job()
	f.tick(j, -24*time.Hour)
	f.now = night.Add(-35 * time.Minute)
	for range 24 {
		before := f.calls.Load()
		f.tick(j, 5*time.Minute)
		if ran := f.calls.Load() > before; ran != f.now.Equal(night) {
			t.Fatalf("at %s: ran = %v", f.now, ran)
		}
	}
	if want := (reconcile.Period{From: night.Add(-72 * time.Hour), To: night}); f.asked != want {
		t.Fatalf("period = %v, want the last 3 days %v", f.asked, want)
	}
}

func TestTwoReplicasRunOneCheck(t *testing.T) {
	f := newFixture(t)
	jobs := []*reconcile.Job{f.job(), f.job()}
	var wg sync.WaitGroup
	for _, j := range jobs {
		wg.Go(func() {
			if err := j.Tick(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := f.calls.Load(); n != 1 {
		t.Fatalf("%d checks, want 1", n)
	}
}

func TestAFailedRunChangesNothing(t *testing.T) {
	f := newFixture(t)
	j := f.job()
	f.diffs = []reconcile.Difference{diff("a", "o1")}
	f.tick(j, 0)
	f.tick(j, 15*time.Minute)
	f.diffs, f.err = nil, errors.New("order is down")
	f.now = night.Add(24 * time.Hour)
	for range 2 {
		if err := j.Tick(t.Context()); !errors.Is(err, f.err) {
			t.Fatalf("tick = %v, want the error of the check", err)
		}
	}
	if n := f.calls.Load(); n != 4 {
		t.Fatalf("%d checks, want 4: the failed run is tried again", n)
	}
	f.wantOpen(j, "after the failed runs", reconcile.Subject{Rule: "a", ID: "o1"})
}

func TestTheGaugesShowOpenItemsAndTheLastSuccess(t *testing.T) {
	f := newFixture(t)
	j := f.job()
	f.diffs = []reconcile.Difference{diff("a", "o1")}
	f.tick(j, 0)
	f.diffs = append(f.diffs, diff("b", "o2"))
	f.tick(j, 15*time.Minute)

	reader := sdkmetric.NewManualReader()
	if _, err := j.RegisterMetrics(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter("test")); err != nil {
		t.Fatal(err)
	}
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &rm); err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, m := range rm.ScopeMetrics[0].Metrics {
		for _, dp := range m.Data.(metricdata.Gauge[int64]).DataPoints {
			rule, _ := dp.Attributes.Value(attribute.Key("rule"))
			got[m.Name+"/"+rule.AsString()] = dp.Value
		}
	}
	want := map[string]int64{
		"reconciliation.open_items/a": 1, "reconciliation.open_items/b": 0,
		"reconciliation.last_success/": f.now.Unix(),
	}
	if len(got) != len(want) {
		t.Fatalf("gauges = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %d, want %d", k, got[k], v)
		}
	}
}
