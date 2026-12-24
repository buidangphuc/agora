package review

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
)

func sampledIDs(seed int64, rate float64) []string {
	w := New(Config{Seed: seed, SampleRate: rate})
	var out []string
	for i := range 1000 {
		if id := fmt.Sprintf("t-%04d", i); w.sampled(id) {
			out = append(out, id)
		}
	}
	return out
}

func TestTheSampleIsStablePerSeedAndOnlyGrowsWithTheRate(t *testing.T) {
	if got := len(sampledIDs(42, 0)); got != 0 {
		t.Errorf("rate 0 samples %d of 1000", got)
	}
	if got := len(sampledIDs(42, 1)); got != 1000 {
		t.Errorf("rate 1 samples %d of 1000", got)
	}
	small := sampledIDs(42, 0.05)
	if len(small) < 30 || len(small) > 70 {
		t.Errorf("rate 0.05 samples %d of 1000, want 30 to 70", len(small))
	}
	if !slices.Equal(small, sampledIDs(42, 0.05)) {
		t.Error("the same seed samples another set")
	}
	if slices.Equal(sampledIDs(1, 0.5), sampledIDs(2, 0.5)) {
		t.Error("seeds 1 and 2 sample the same traces")
	}
	large := sampledIDs(42, 0.2)
	for _, id := range small {
		if !slices.Contains(large, id) {
			t.Errorf("%s is sampled at 0.05 and not at 0.2", id)
		}
	}
}

var errPage = errors.New("langfuse unavailable")

type pagedTraces struct {
	langfuse.API
	pages    [][]langfuse.Trace
	failPage int
	calls    []langfuse.TracesQuery
}

func (f *pagedTraces) ListTraces(_ context.Context, q langfuse.TracesQuery) (langfuse.TracePage, error) {
	f.calls = append(f.calls, q)
	if q.Page == f.failPage {
		return langfuse.TracePage{}, errPage
	}
	return langfuse.TracePage{Traces: f.pages[q.Page-1], TotalPages: len(f.pages)}, nil
}

func countingPool(t *testing.T, dials *int) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig("postgres://eval@127.0.0.1:5432/eval?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.DialFunc = func(context.Context, string, string) (net.Conn, error) {
		*dials++
		return nil, errors.New("connection refused")
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestNothingIsCopiedWhenALaterPageFails(t *testing.T) {
	flagged := []langfuse.Trace{{ID: "t1", Tags: []string{"assistant", "guard_fail"}}}
	lf := &pagedTraces{pages: [][]langfuse.Trace{flagged, flagged}, failPage: 2}
	var dials int
	w := New(Config{Pool: countingPool(t, &dials), Langfuse: lf})
	if err := w.PollOnce(t.Context()); !errors.Is(err, errPage) {
		t.Errorf("err = %v, want %v", err, errPage)
	}
	if len(lf.calls) != 2 || dials != 0 {
		t.Errorf("%d pages asked and %d database dials, want 2 and 0", len(lf.calls), dials)
	}
	if got := w.Stats().PollErrors; got != 1 {
		t.Errorf("poll errors = %d, want 1", got)
	}
}

func TestAPollAsksForEveryPageWithinTheRetention(t *testing.T) {
	for name, tc := range map[string]struct{ days, pageSize, limit int }{
		"no retention reads the whole history": {0, 7, 7},
		"a retention of 90 days":               {90, 7, 7},
		"a page size below 1 reads 50":         {0, -1, 50},
	} {
		t.Run(name, func(t *testing.T) {
			lf := &pagedTraces{pages: make([][]langfuse.Trace, 3)}
			before := time.Now()
			if err := New(Config{Langfuse: lf, PageSize: tc.pageSize, RetentionDays: tc.days}).PollOnce(t.Context()); err != nil {
				t.Fatal(err)
			}
			after := time.Now()
			if len(lf.calls) != 3 {
				t.Fatalf("calls = %+v, want 3", lf.calls)
			}
			from := lf.calls[0].From
			age := time.Duration(tc.days) * 24 * time.Hour
			if tc.days == 0 && !from.IsZero() {
				t.Errorf("from = %v, want no lower bound", from)
			}
			if tc.days > 0 && (from.Before(before.Add(-age)) || from.After(after.Add(-age))) {
				t.Errorf("from = %v, want %v before the poll", from, age)
			}
			for i, q := range lf.calls {
				if want := (langfuse.TracesQuery{Tag: "assistant", From: from, Page: i + 1, Limit: tc.limit}); q != want {
					t.Errorf("call %d = %+v, want %+v", i, q, want)
				}
			}
		})
	}
}
