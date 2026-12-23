package analytics_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/apache/arrow-go/v18/parquet/pqarrow"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/analytics"
)

func TestPullIdempotent(t *testing.T) {
	pool := newDB(t)
	src := &fakeSource{}
	var evs []analytics.Event
	for i := 1; i <= 3; i++ {
		seed(t, pool, trace{id: uid(i), user: "h" + uid(i), arm: "A", latency: 10, cost: 0.001})
		evs = append(evs, ev("impression", uid(i), "req-"+uid(i)))
	}
	evs = append(evs, ev("card_click", uid(1), "req-"+uid(1)), ev("add_to_cart", uid(2), "req-"+uid(2)))
	src.set(evs...)
	p := puller(pool, &fakeConsent{all: true}, src)
	pull(t, p)
	labels1 := behaviourCount(t, pool)
	days1 := count(t, pool, `SELECT count(*) FROM eval_ab_daily`)
	r1, c1, a1, _, _, _ := armMetrics(t, pool, "A", "2026-11-30")
	pull(t, p)
	pull(t, puller(pool, &fakeConsent{all: true}, src))
	if got := behaviourCount(t, pool); got != labels1 || labels1 != 2 {
		t.Errorf("labels after repeat pulls = %d, first = %d, want 2 both", got, labels1)
	}
	if got := count(t, pool, `SELECT count(*) FROM eval_ab_daily`); got != days1 || days1 != 1 {
		t.Errorf("aggregate rows = %d, first = %d, want 1 both", got, days1)
	}
	r2, c2, a2, _, _, _ := armMetrics(t, pool, "A", "2026-11-30")
	if r1 != r2 || !near(*c1, *c2) || !near(*a1, *a2) {
		t.Errorf("aggregates changed between pulls: %v %v %v vs %v %v %v", r1, *c1, *a1, r2, *c2, *a2)
	}
}

func TestArmAggregates_ER19(t *testing.T) {
	pool := newDB(t)
	src := &fakeSource{}
	var evs []analytics.Event
	type armSpec struct {
		arm          string
		off          int
		clicks, cart int
	}
	for _, a := range []armSpec{{"A", 0, 20, 10}, {"B", 1000, 30, 15}} {
		for i := 0; i < 100; i++ {
			u := uid(a.off + i)
			seed(t, pool, trace{id: "t" + u, user: "h" + u, arm: a.arm, latency: 10, cost: 0.001})
			evs = append(evs, ev("impression", u, "req-t"+u))
			if i < a.clicks {
				evs = append(evs, ev("card_click", u, "req-t"+u))
			} else if i < a.clicks+a.cart {
				evs = append(evs, ev("add_to_cart", u, "req-t"+u))
			}
		}
	}
	src.set(evs...)
	pull(t, puller(pool, &fakeConsent{all: true}, src))
	for arm, want := range map[string][2]float64{"A": {0.2, 0.1}, "B": {0.3, 0.15}} {
		replies, click, cart, _, _, _ := armMetrics(t, pool, arm, "2026-11-30")
		if replies != 100 {
			t.Errorf("arm %s replies = %d, want 100", arm, replies)
		}
		if click == nil || !near(*click, want[0]) {
			t.Errorf("arm %s card_click_rate = %v, want %v", arm, click, want[0])
		}
		if cart == nil || !near(*cart, want[1]) {
			t.Errorf("arm %s add_to_cart_rate = %v, want %v", arm, cart, want[1])
		}
	}
}

func writeExport(t *testing.T, path string, events []analytics.Event) {
	t.Helper()
	schema := arrow.NewSchema([]arrow.Field{
		{Name: "action", Type: arrow.BinaryTypes.String},
		{Name: "principal_id", Type: arrow.BinaryTypes.String},
		{Name: "impression_id", Type: arrow.BinaryTypes.String},
	}, nil)
	b := array.NewRecordBuilder(memory.DefaultAllocator, schema)
	defer b.Release()
	for _, e := range events {
		for i, v := range []string{e.Action, e.PrincipalID, e.ImpressionID} {
			b.Field(i).(*array.StringBuilder).Append(v)
		}
	}
	rec := b.NewRecord()
	defer rec.Release()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w, err := pqarrow.NewFileWriter(schema, f, nil, pqarrow.DefaultWriterProps())
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Write(rec); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestPullReadsParquetExportDir(t *testing.T) {
	pool := newDB(t)
	for _, id := range []string{"p1", "p2", "p3"} {
		seed(t, pool, trace{id: id, user: "h-" + id, arm: "A"})
	}
	dir := t.TempDir()
	writeExport(t, filepath.Join(dir, "ai_events_1.parquet"), []analytics.Event{
		ev("impression", "u1", "req-p1"), ev("card_click", "u1", "req-p1"),
		ev("impression", "u2", "req-p2"), ev("add_to_cart", "u2", "req-p2"),
		ev("impression", "u3", "req-p3"), ev("card_click", "u3", "req-p3"),
	})
	p := analytics.New(analytics.Config{Pool: pool, Consent: &fakeConsent{granted: map[string]bool{"u1": true, "u2": true}}, Dir: dir})
	pull(t, p)

	if got := p.Stats(); got.Errors != 0 || got.DroppedNoConsent != 1 {
		t.Fatalf("stats = %+v, want no errors and 1 unconsented row dropped", got)
	}
	if got := behaviourLabels(t, pool); len(got) != 2 || got["p1"] != "pass" || got["p2"] != "pass" {
		t.Errorf("labels = %v, want p1 and p2 pass", got)
	}
	_, click, cart, _, _, _ := armMetrics(t, pool, "A", "2026-11-30")
	if click == nil || !near(*click, 0.5) || cart == nil || !near(*cart, 0.5) {
		t.Errorf("card_click_rate = %v, add_to_cart_rate = %v, want 0.5 and 0.5", click, cart)
	}
}

func TestAggregatesConsentedOnly(t *testing.T) {
	pool := newDB(t)
	src := &fakeSource{}
	granted := map[string]bool{}
	var evs []analytics.Event
	for i := 0; i < 150; i++ {
		u := uid(i)
		seed(t, pool, trace{id: "t" + u, user: "h" + u, arm: "A", latency: 10, cost: 0.001})
		evs = append(evs, ev("impression", u, "req-t"+u))
		if i < 100 {
			granted[u] = true
			if i < 20 {
				evs = append(evs, ev("card_click", u, "req-t"+u))
			}
		} else {
			evs = append(evs, ev("card_click", u, "req-t"+u))
		}
	}
	src.set(evs...)
	pull(t, puller(pool, &fakeConsent{granted: granted}, src))
	replies, click, cart, _, _, _ := armMetrics(t, pool, "A", "2026-11-30")
	if replies != 150 {
		t.Errorf("replies = %d, want 150 (all non-synthetic snapshotted traces)", replies)
	}
	if click == nil || !near(*click, 0.2) {
		t.Errorf("card_click_rate = %v, want 0.2 over the 100 consented impressions", click)
	}
	if cart != nil && !near(*cart, 0) {
		t.Errorf("add_to_cart_rate = %v, want 0", *cart)
	}
	if n := behaviourCount(t, pool); n != 20 {
		t.Errorf("behaviour labels = %d, want 20 (consented clicks only)", n)
	}
}

func TestPullErrorSurvived(t *testing.T) {
	t.Run("missing dir", func(t *testing.T) {
		pool := newDB(t)
		p := analytics.New(analytics.Config{Pool: pool, Consent: &fakeConsent{all: true}, Dir: filepath.Join(t.TempDir(), "absent")})
		if err := p.PullOnce(t.Context()); err != nil {
			t.Fatalf("PullOnce must not return error: %v", err)
		}
		if got := p.Stats().Errors; got != 1 {
			t.Errorf("errors = %d, want 1", got)
		}
		if err := p.PullOnce(t.Context()); err != nil {
			t.Fatalf("next cycle: %v", err)
		}
		if got := p.Stats().Errors; got != 2 {
			t.Errorf("errors after second cycle = %d, want 2", got)
		}
	})
	t.Run("corrupt file", func(t *testing.T) {
		pool := newDB(t)
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "ai_events_bad.parquet"), []byte("this is not parquet"), 0o600); err != nil {
			t.Fatal(err)
		}
		p := analytics.New(analytics.Config{Pool: pool, Consent: &fakeConsent{all: true}, Dir: dir})
		if err := p.PullOnce(t.Context()); err != nil {
			t.Fatalf("PullOnce must not return error: %v", err)
		}
		if got := p.Stats().Errors; got != 1 {
			t.Errorf("errors = %d, want 1", got)
		}
		if n := behaviourCount(t, pool); n != 0 {
			t.Errorf("labels = %d, want 0", n)
		}
	})
	t.Run("source error", func(t *testing.T) {
		pool := newDB(t)
		src := &fakeSource{err: errors.New("boom")}
		p := puller(pool, &fakeConsent{all: true}, src)
		if err := p.PullOnce(t.Context()); err != nil {
			t.Fatalf("PullOnce must not return error: %v", err)
		}
		if got := p.Stats().Errors; got != 1 {
			t.Errorf("errors = %d, want 1", got)
		}
	})
}

func TestUnknownImpressionSkipped(t *testing.T) {
	pool := newDB(t)
	src := &fakeSource{}
	src.set(ev("impression", "u1", "req-ghost"), ev("card_click", "u1", "req-ghost"))
	pull(t, puller(pool, &fakeConsent{all: true}, src))
	if n := behaviourCount(t, pool); n != 0 {
		t.Errorf("labels = %d, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_ab_daily`); n != 0 {
		t.Errorf("aggregate rows = %d, want 0", n)
	}
}

func TestLateSnapshotLabelledLater(t *testing.T) {
	pool := newDB(t)
	src := &fakeSource{}
	src.set(ev("impression", "u1", "req-late"), ev("card_click", "u1", "req-late"))
	p := puller(pool, &fakeConsent{all: true}, src)
	pull(t, p)
	if n := behaviourCount(t, pool); n != 0 {
		t.Fatalf("labels after first pull = %d, want 0", n)
	}
	seed(t, pool, trace{id: "late", user: "h-u1", arm: "A", request: "req-late"})
	pull(t, p)
	got := behaviourLabels(t, pool)
	if len(got) != 1 || got["late"] != "pass" {
		t.Errorf("labels after second pull = %v, want late=pass", got)
	}
}
