package vectorsweep_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/vectorsweep"
)

type fakeStore struct {
	docs     []index.PendingVector
	written  map[string]int
	keep     bool
	conflict map[string]bool
	writeErr map[string]error
	listErr  error
}

func newStore(n int) *fakeStore {
	f := &fakeStore{written: map[string]int{}, conflict: map[string]bool{}, writeErr: map[string]error{}}
	for i := range n {
		f.docs = append(f.docs, index.PendingVector{ID: fmt.Sprintf("l%04d", i), Title: fmt.Sprintf("secret title %04d", i), Description: "secret text"})
	}
	return f
}

func (f *fakeStore) PendingVectors(_ context.Context, after string, limit int) ([]index.PendingVector, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	var out []index.PendingVector
	for _, d := range f.docs {
		if d.ID > after && (f.keep || f.written[d.ID] == 0) && len(out) < limit {
			out = append(out, d)
		}
	}
	return out, nil
}

func (f *fakeStore) SetVector(_ context.Context, p index.PendingVector, _ []float32) (bool, error) {
	if err := f.writeErr[p.ID]; err != nil {
		return false, err
	}
	if f.conflict[p.ID] {
		return false, nil
	}
	f.written[p.ID]++
	return true, nil
}

type fakeEmbedder struct {
	calls []string
	fail  func(text string) bool
}

func (f *fakeEmbedder) Embed(_ context.Context, text string) ([]float32, error) {
	f.calls = append(f.calls, text)
	if f.fail != nil && f.fail(text) {
		return nil, fmt.Errorf("status 422: input was %q", text)
	}
	return []float32{1}, nil
}

func sweeper(s vectorsweep.Store, e vectorsweep.Embedder) (*vectorsweep.Sweeper, *bytes.Buffer) {
	var logs bytes.Buffer
	return vectorsweep.New(s, e, slog.New(slog.NewTextHandler(&logs, nil))), &logs
}

func sweep(t *testing.T, s *vectorsweep.Sweeper) {
	t.Helper()
	if err := s.Sweep(context.Background()); err != nil {
		t.Fatalf("Sweep: %v", err)
	}
}

func TestSweep_HealsMoreThanOneBatch(t *testing.T) {
	store := newStore(2*vectorsweep.BatchSize + 7)
	s, logs := sweeper(store, &fakeEmbedder{})
	sweep(t, s)
	if len(store.written) != len(store.docs) {
		t.Errorf("healed %d documents, want %d", len(store.written), len(store.docs))
	}
	if n := strings.Count(logs.String(), "\n"); n != 1 {
		t.Errorf("log lines = %d, want 1:\n%s", n, logs)
	}
}

func TestSweep_NothingPendingLogsNothing(t *testing.T) {
	s, logs := sweeper(newStore(0), &fakeEmbedder{})
	sweep(t, s)
	if logs.Len() != 0 {
		t.Errorf("an idle sweep logged: %s", logs)
	}
}

func TestSweep_ModelServerDownStopsEarlyWithOneLine(t *testing.T) {
	store := newStore(50)
	down := true
	embed := &fakeEmbedder{fail: func(string) bool { return down }}
	s, logs := sweeper(store, embed)
	for i := 1; i <= 3; i++ {
		sweep(t, s)
		if n := strings.Count(logs.String(), "\n"); n != i {
			t.Fatalf("log lines after sweep %d = %d:\n%s", i, n, logs)
		}
	}
	if len(store.written) != 0 {
		t.Errorf("wrote %v while the model server was down", store.written)
	}
	if want := 3 * vectorsweep.MaxConsecutiveFailures; len(embed.calls) != want {
		t.Errorf("embed calls = %d, want %d", len(embed.calls), want)
	}
	if strings.Contains(logs.String(), "secret") {
		t.Errorf("listing text reached the logs:\n%s", logs)
	}

	down = false
	sweep(t, s)
	if len(store.written) != len(store.docs) {
		t.Errorf("one sweep after recovery healed %d, want %d", len(store.written), len(store.docs))
	}
}

func TestSweep_FailingDocumentsDoNotBlockTheOthers(t *testing.T) {
	store := newStore(vectorsweep.BatchSize + 20)
	poison := vectorsweep.MaxConsecutiveFailures + 3
	embed := &fakeEmbedder{fail: func(text string) bool {
		var n int
		_, _ = fmt.Sscanf(text, "secret title %d", &n)
		return n < poison
	}}
	store.writeErr["l0050"] = errors.New("status 400")
	s, logs := sweeper(store, embed)
	for range 3 {
		sweep(t, s)
	}
	if want := len(store.docs) - poison - 1; len(store.written) != want {
		t.Errorf("healed %d documents, want %d", len(store.written), want)
	}
	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("log lines = %d, want one per sweep:\n%s", len(lines), logs)
	}
	named := 0
	for _, line := range lines {
		failed := !strings.Contains(line, "write_failed=0")
		if got := strings.Contains(line, `last_write_error="status 400"`); got != failed {
			t.Errorf("write failed = %v, reason logged = %v: %s", failed, got, line)
		}
		if failed {
			named++
		}
	}
	if named == 0 {
		t.Errorf("no sweep met the refused write:\n%s", logs)
	}
	if strings.Contains(logs.String(), "secret") {
		t.Errorf("listing text reached the logs:\n%s", logs)
	}
}

func TestSweep_StaleReadsDoNotLoop(t *testing.T) {
	store := newStore(2 * vectorsweep.BatchSize)
	store.keep = true
	embed := &fakeEmbedder{}
	s, _ := sweeper(store, embed)
	sweep(t, s)
	if len(embed.calls) != len(store.docs) {
		t.Errorf("embed calls = %d, want one per document (%d)", len(embed.calls), len(store.docs))
	}
}

func TestSweep_ConflictIsNotAFailure(t *testing.T) {
	store := newStore(20)
	for _, d := range store.docs[:10] {
		store.conflict[d.ID] = true
	}
	s, logs := sweeper(store, &fakeEmbedder{})
	sweep(t, s)
	if len(store.written) != 10 {
		t.Errorf("healed %d documents behind the conflicts, want 10", len(store.written))
	}
	if !strings.Contains(logs.String(), "level=INFO") {
		t.Errorf("a conflict must not warn: %s", logs)
	}
}

func TestSweep_ReadFailureIsReturnedAndNextSweepWorks(t *testing.T) {
	store := newStore(3)
	store.listErr = errors.New("cluster down")
	s, logs := sweeper(store, &fakeEmbedder{})
	if err := s.Sweep(context.Background()); !errors.Is(err, store.listErr) {
		t.Fatalf("Sweep = %v, want the read error", err)
	}
	if logs.Len() != 0 {
		t.Errorf("the scheduler logs the returned error, the sweep must not repeat it: %s", logs)
	}
	store.listErr = nil
	sweep(t, s)
	if len(store.written) != 3 {
		t.Errorf("healed %d after recovery, want 3", len(store.written))
	}
}

func TestSweep_StopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	store := newStore(10)
	embed := &fakeEmbedder{fail: func(string) bool { cancel(); return true }}
	s, logs := sweeper(store, embed)
	if err := s.Sweep(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Sweep = %v, want context.Canceled", err)
	}
	if len(embed.calls) != 1 || logs.Len() != 0 {
		t.Errorf("calls = %d, logs = %q after a cancel", len(embed.calls), logs)
	}
}
