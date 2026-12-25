package duckdb

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
)

const writeBound = 5 * time.Second

func fillTable(t testing.TB, w *Writer, table string, rows int) {
	t.Helper()
	for _, q := range []string{
		fmt.Sprintf("INSERT INTO %s (event_id, occurred_at) SELECT md5(i::VARCHAR), TIMESTAMP '2026-09-01' FROM range(%d) t(i)", table, rows),
		"CHECKPOINT",
	} {
		if _, err := w.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

func hashID(prefix string, i int) string {
	return fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%s-%d", prefix, i)))
}

func orderFact(id, listing, buyer string) *warehouse.OrderFactRecord {
	return &warehouse.OrderFactRecord{
		EventID: id, OrderID: "o-" + id, ListingID: listing, SellerID: "s1", BuyerID: buyer,
		Quantity: 1, UnitPrice: 10, Currency: "VND", OccurredAt: erAt, RecordedAt: erAt, Status: "PAID",
	}
}

func TestBatchOnALargeTableStaysInsideTheWriteBound(t *testing.T) {
	const stored, batchSize = 1_000_000, 500
	ctx := context.Background()
	tracking := make([]*warehouse.TrackingRecord, batchSize)
	facts := make([]*warehouse.OrderFactRecord, batchSize)
	for i := range batchSize {
		id := hashID("new", i)
		tracking[i] = &warehouse.TrackingRecord{EventID: id, EventType: "view", OccurredAt: erAt}
		facts[i] = orderFact(id, "l1", "b1")
	}
	for table, write := range map[string]func(*Writer) error{
		warehouse.TableName:           func(w *Writer) error { return w.Write(ctx, tracking) },
		warehouse.OrderFactsTableName: func(w *Writer) error { return w.WriteOrderFacts(ctx, facts) },
	} {
		t.Run(table, func(t *testing.T) {
			w := openAt(t, filepath.Join(t.TempDir(), "large.duckdb"), erAt)
			defer w.Close()
			fillTable(t, w, table, stored)
			start := time.Now()
			if err := write(w); err != nil {
				t.Fatal(err)
			}
			if took := time.Since(start); took >= writeBound {
				t.Errorf("a batch of %d on %d rows took %s, want under %s", batchSize, stored, took, writeBound)
			}
			if got := count(t, w, table); got != stored+batchSize {
				t.Errorf("rows = %d, want %d", got, stored+batchSize)
			}
		})
	}
}

func TestBatchKeepsTheFirstRowOfAnEventID(t *testing.T) {
	ctx := context.Background()
	w := openMem(t)
	track := func(id, listing string) *warehouse.TrackingRecord {
		return &warehouse.TrackingRecord{EventID: id, EventType: "view", ListingID: listing, OccurredAt: erAt}
	}
	erWrite(t, w, track("e0", "stored"))
	erWrite(t, w, track("e1", "first"), track("e0", "late"), track("e1", "second"))
	for _, batch := range [][]*warehouse.OrderFactRecord{
		{orderFact("e0", "stored", "b")},
		{orderFact("e1", "first", "b"), orderFact("e0", "late", "b"), orderFact("e1", "second", "b")},
	} {
		if err := w.WriteOrderFacts(ctx, batch); err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range []string{warehouse.TableName, warehouse.OrderFactsTableName} {
		got := erStrings(t, w, "SELECT event_id || '=' || listing_id FROM "+table+" ORDER BY 1")
		if fmt.Sprint(got) != "[e0=stored e1=first]" {
			t.Errorf("%s = %v, want [e0=stored e1=first]", table, got)
		}
	}
	if _, _, dup, _ := counters(t, w); dup != 2 {
		t.Errorf("duplicates_skipped = %d, want 2", dup)
	}
}

func TestBatchFailureInTheMiddleStoresNothing(t *testing.T) {
	ctx := context.Background()
	w := openMem(t)
	exec := func(q string) {
		t.Helper()
		if _, err := w.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.EraseUser(ctx, "gone"); err != nil {
		t.Fatal(err)
	}
	tracking := []*warehouse.TrackingRecord{
		erTrack("e1", "u1", "s", "a", "ga"), erTrack("e1", "u1", "s", "a", "ga"), erTrack("e2", "gone", "s", "a", "ga"),
	}
	facts := []*warehouse.OrderFactRecord{orderFact("e1", "l", "b"), orderFact("e2", "l", "")}

	exec("ALTER TABLE tracking_events ALTER properties SET NOT NULL")
	exec("ALTER TABLE order_facts ALTER buyer_id SET NOT NULL")
	if err := w.Write(ctx, tracking); err == nil {
		t.Error("Write returned nil although the last row cannot be stored")
	}
	if err := w.WriteOrderFacts(ctx, facts); err == nil {
		t.Error("WriteOrderFacts returned nil although the last row cannot be stored")
	}
	for _, table := range []string{warehouse.TableName, warehouse.OrderFactsTableName, warehouse.CountersTableName} {
		if n := count(t, w, table); n != 0 {
			t.Errorf("%s holds %d rows after a failed batch, want 0", table, n)
		}
	}

	exec("ALTER TABLE tracking_events ALTER properties DROP NOT NULL")
	exec("ALTER TABLE order_facts ALTER buyer_id DROP NOT NULL")
	erWrite(t, w, tracking...)
	if err := w.WriteOrderFacts(ctx, facts); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{warehouse.TableName, warehouse.OrderFactsTableName} {
		if n := count(t, w, table); n != 2 {
			t.Errorf("%s holds %d rows after the retry, want 2", table, n)
		}
	}
}

func TestBatchStoresALateEventOfAnErasedUserOnceUnderThePseudonym(t *testing.T) {
	w := erOpen(t, erSecret)
	erErase(t, w, "user-late")
	pseudo := erPseudonym(t, w, "user-late")
	late := erTrack("late-1", "user-late", "sess-late", "anon-late", "GA1.1.late")
	for range 2 {
		erWrite(t, w, late, late)
	}
	if n := count(t, w, warehouse.TableName); n != 1 {
		t.Errorf("rows = %d, want 1", n)
	}
	if n := erScalar(t, w, `SELECT count(*) FROM tracking_events WHERE principal_id = ? AND session_id = ?
AND anonymous_id = ? AND properties IS NULL AND ga_client_id IS NULL`, pseudo, pseudo, pseudo); n != 1 {
		t.Errorf("rows under the pseudonym = %d, want 1", n)
	}
	erRequireNoTrace(t, w, "user-late", "sess-late", "anon-late", "GA1.1.late")
}
