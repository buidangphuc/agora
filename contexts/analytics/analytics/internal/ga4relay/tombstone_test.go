package ga4relay

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
)

func TestLateConsentedEventOfErasedBuyerWritesNoMapping(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	store, err := NewSQLMappingStore(ctx, db, time.Now, "test-secret")
	if err != nil {
		t.Fatal(err)
	}
	h := NewMappingHandler(store)
	if err := h.Handle(ctx, ev(t, "b1", "111.1", true)); err != nil {
		t.Fatal(err)
	}
	if _, err := NewMappingEraser(store).EraseUser(ctx, "b1"); err != nil {
		t.Fatal(err)
	}

	if err := h.Handle(ctx, ev(t, "b1", "222.2", true)); err != nil {
		t.Fatalf("late event: %v", err)
	}

	if id, ok := mustGet(ctx, t, store, "b1"); ok {
		t.Fatalf("erased buyer has mapping %q", id)
	}
	if n := countRows(t, db, "ga4_relay_client_map"); n != 0 {
		t.Fatalf("rows = %d, want 0", n)
	}
}

func TestConcurrentPutAndEraseLeaveNoMapping(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	store, err := NewSQLMappingStore(ctx, db, time.Now, "test-secret")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 200 {
		buyer := "b" + strconv.Itoa(i)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for _, op := range []func() error{
			func() error { return store.Put(ctx, buyer, "1.1") },
			func() error { return store.Erase(ctx, buyer) },
			func() error { return store.Put(ctx, buyer, "2.2") },
		} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				if err := op(); err != nil {
					t.Errorf("round %d: %v", i, err)
				}
			}()
		}
		close(start)
		wg.Wait()
	}
	if n := countRows(t, db, "ga4_relay_client_map"); n != 0 {
		t.Fatalf("%d of 200 erased buyers have a mapping", n)
	}
	if n := countRows(t, db, "ga4_relay_erased"); n != 200 {
		t.Fatalf("tombstones = %d, want 200", n)
	}
}

func tombstoneOf(t *testing.T, path, secret, buyer string) string {
	t.Helper()
	ctx := context.Background()
	w, err := duckdb.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	s, err := NewSQLMappingStore(ctx, w.DB(), time.Now, secret)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Erase(ctx, buyer); err != nil {
		t.Fatal(err)
	}
	var h string
	if err := w.DB().QueryRow("SELECT user_hmac FROM ga4_relay_erased").Scan(&h); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestTombstoneSurvivesReopenAndHoldsNoClearID(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "relay.duckdb")
	first := tombstoneOf(t, path, "secret-a", "buyer-1")
	other := tombstoneOf(t, filepath.Join(t.TempDir(), "relay.duckdb"), "secret-b", "buyer-1")
	if len(first) != 64 || strings.Contains(first, "buyer-1") || first == other {
		t.Fatalf("tombstones %q and %q, want two different 64 character digests", first, other)
	}

	w, err := duckdb.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	s, err := NewSQLMappingStore(ctx, w.DB(), time.Now, "secret-a")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put(ctx, "buyer-1", "1.1"); err != nil {
		t.Fatal(err)
	}
	if _, ok := mustGet(ctx, t, s, "buyer-1"); ok {
		t.Fatal("the restart forgot the erased buyer")
	}
}
