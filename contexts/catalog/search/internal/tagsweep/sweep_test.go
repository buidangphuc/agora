package tagsweep_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/tagsweep"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/taxonomy"
)

type fakeStore struct {
	docs     []index.PendingTags
	written  map[string]index.Tags
	keep     bool
	conflict map[string]bool
	writeErr map[string]error
	listErr  error
}

func newStore(n int) *fakeStore {
	f := &fakeStore{written: map[string]index.Tags{}, conflict: map[string]bool{}, writeErr: map[string]error{}}
	for i := range n {
		f.docs = append(f.docs, index.PendingTags{ID: fmt.Sprintf("l%04d", i), Title: fmt.Sprintf("secret title %04d", i), Description: "secret text"})
	}
	return f
}

func (f *fakeStore) PendingTags(_ context.Context, after string, limit int) ([]index.PendingTags, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	var out []index.PendingTags
	for _, d := range f.docs {
		_, done := f.written[d.ID]
		if d.ID > after && (f.keep || !done) && len(out) < limit {
			out = append(out, d)
		}
	}
	return out, nil
}

func (f *fakeStore) SetTags(_ context.Context, p index.PendingTags, tags index.Tags) (bool, error) {
	if err := f.writeErr[p.ID]; err != nil {
		return false, err
	}
	if f.conflict[p.ID] {
		return false, nil
	}
	f.written[p.ID] = tags
	return true, nil
}

type fakeClassifier struct {
	calls  []taxonomy.Listing
	result taxonomy.Classification
	fail   func(title string) bool
}

func (f *fakeClassifier) Classify(_ context.Context, l taxonomy.Listing) (taxonomy.Classification, error) {
	f.calls = append(f.calls, l)
	if f.fail != nil && f.fail(l.Title) {
		return taxonomy.Classification{}, fmt.Errorf("invalid title %q", l.Title)
	}
	return f.result, nil
}

func sweeper(s tagsweep.Store, c taxonomy.Classifier) (*tagsweep.Sweeper, *bytes.Buffer) {
	var logs bytes.Buffer
	return tagsweep.New(s, c, slog.New(slog.NewTextHandler(&logs, nil))), &logs
}

func sweep(t *testing.T, s *tagsweep.Sweeper) {
	t.Helper()
	if err := s.Sweep(context.Background()); err != nil {
		t.Fatalf("Sweep: %v", err)
	}
}

func TestSweep_ClassifiesTheStoredFieldsAndKeepsTheOptions(t *testing.T) {
	store := newStore(0)
	store.docs = []index.PendingTags{{
		ID: "l1", Title: "Áo khoác", Description: "chống nước", CategoryID: "cat-fashion",
		SKUs: []index.SkuDoc{
			{VariantID: "v1", SkuCode: "S1", Name: "Đỏ", Price: 10, Stock: 3, InStock: true, StockVersion: 7, Attrs: []string{"color:do", "material:len"}},
			{VariantID: "v2", SkuCode: "S2", Name: "Đen", Price: 20, Attrs: []string{"color:den"}},
		},
	}}
	cls := &fakeClassifier{result: taxonomy.Classification{
		FacetTags: []string{"feature:chong-nuoc"}, TagLabels: []string{"feature:chong-nuoc=Chống nước"},
		VariantTags: map[string][]string{"v1": {"capacity:512gb"}}, SKULabels: []string{"capacity:512gb=512GB"},
	}}
	s, _ := sweeper(store, cls)
	sweep(t, s)

	wantIn := taxonomy.Listing{
		Title: "Áo khoác", Description: "chống nước", CategoryID: "cat-fashion",
		Variants: []taxonomy.Variant{
			{ID: "v1", Name: "Đỏ", SkuCode: "S1", Price: 10, Stock: 3},
			{ID: "v2", Name: "Đen", SkuCode: "S2", Price: 20},
		},
	}
	if len(cls.calls) != 1 || !reflect.DeepEqual(cls.calls[0], wantIn) {
		t.Errorf("classified %+v, want %+v", cls.calls, wantIn)
	}
	want := index.Tags{
		FacetTags: []string{"feature:chong-nuoc"}, TagLabels: []string{"feature:chong-nuoc=Chống nước"}, SKULabels: []string{"capacity:512gb=512GB"},
		SKUs: []index.SkuDoc{
			{VariantID: "v1", SkuCode: "S1", Name: "Đỏ", Price: 10, Stock: 3, InStock: true, StockVersion: 7, Attrs: []string{"capacity:512gb", "color:do"}},
			{VariantID: "v2", SkuCode: "S2", Name: "Đen", Price: 20, Attrs: []string{"color:den"}},
		},
	}
	if got := store.written["l1"]; !reflect.DeepEqual(got, want) {
		t.Errorf("wrote %+v, want %+v", got, want)
	}
}

func TestSweep_HealsMoreThanOneBatch(t *testing.T) {
	store := newStore(2*tagsweep.BatchSize + 7)
	s, logs := sweeper(store, &fakeClassifier{})
	sweep(t, s)
	if len(store.written) != len(store.docs) {
		t.Errorf("healed %d documents, want %d", len(store.written), len(store.docs))
	}
	if n := strings.Count(logs.String(), "\n"); n != 1 {
		t.Errorf("log lines = %d, want 1:\n%s", n, logs)
	}
}

func TestSweep_NothingPendingLogsNothing(t *testing.T) {
	s, logs := sweeper(newStore(0), &fakeClassifier{})
	sweep(t, s)
	if logs.Len() != 0 {
		t.Errorf("an idle sweep logged: %s", logs)
	}
}

func TestSweep_ClassifierDownStopsEarlyWithOneLine(t *testing.T) {
	store := newStore(50)
	down := true
	cls := &fakeClassifier{fail: func(string) bool { return down }}
	s, logs := sweeper(store, cls)
	for i := 1; i <= 3; i++ {
		sweep(t, s)
		if n := strings.Count(logs.String(), "\n"); n != i {
			t.Fatalf("log lines after sweep %d = %d:\n%s", i, n, logs)
		}
	}
	if len(store.written) != 0 {
		t.Errorf("wrote %v while the classifier was down", store.written)
	}
	if want := 3 * tagsweep.MaxConsecutiveFailures; len(cls.calls) != want {
		t.Errorf("classify calls = %d, want %d", len(cls.calls), want)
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
	store := newStore(tagsweep.BatchSize + 20)
	poison := tagsweep.MaxConsecutiveFailures + 3
	cls := &fakeClassifier{fail: func(title string) bool {
		var n int
		_, _ = fmt.Sscanf(title, "secret title %d", &n)
		return n < poison
	}}
	store.writeErr["l0050"] = errors.New("status 400")
	s, logs := sweeper(store, cls)
	for range 3 {
		sweep(t, s)
	}
	if want := len(store.docs) - poison - 1; len(store.written) != want {
		t.Errorf("healed %d documents, want %d", len(store.written), want)
	}
	if !strings.Contains(logs.String(), `last_write_error="status 400"`) {
		t.Errorf("no sweep named the refused write:\n%s", logs)
	}
	if strings.Contains(logs.String(), "secret") {
		t.Errorf("listing text reached the logs:\n%s", logs)
	}
}

func TestSweep_StaleReadsDoNotLoop(t *testing.T) {
	store := newStore(2 * tagsweep.BatchSize)
	store.keep = true
	cls := &fakeClassifier{}
	s, _ := sweeper(store, cls)
	sweep(t, s)
	if len(cls.calls) != len(store.docs) {
		t.Errorf("classify calls = %d, want one per document (%d)", len(cls.calls), len(store.docs))
	}
}

func TestSweep_ConflictIsNotAFailure(t *testing.T) {
	store := newStore(20)
	for _, d := range store.docs[:10] {
		store.conflict[d.ID] = true
	}
	s, logs := sweeper(store, &fakeClassifier{})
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
	s, logs := sweeper(store, &fakeClassifier{})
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
	cls := &fakeClassifier{fail: func(string) bool { cancel(); return true }}
	s, logs := sweeper(newStore(10), cls)
	if err := s.Sweep(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Sweep = %v, want context.Canceled", err)
	}
	if len(cls.calls) != 1 || logs.Len() != 0 {
		t.Errorf("calls = %d, logs = %q after a cancel", len(cls.calls), logs)
	}
}
