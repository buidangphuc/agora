package ga4relay

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
)

// ledgerContract runs the same Ledger behaviour against every implementation.
func ledgerContract(t *testing.T, mk func(t *testing.T, clk *fakeClock) Ledger) {
	ctx := context.Background()
	t.Run("unknown order is not sent", func(t *testing.T) {
		l := mk(t, &fakeClock{t: time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)})
		if ok, err := l.Sent(ctx, "o1"); err != nil || ok {
			t.Fatalf("Sent = %v,%v; want false,nil", ok, err)
		}
	})
	t.Run("marked order is sent, others are not", func(t *testing.T) {
		l := mk(t, &fakeClock{t: time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)})
		if err := l.MarkSent(ctx, "o1"); err != nil {
			t.Fatal(err)
		}
		if ok, _ := l.Sent(ctx, "o1"); !ok {
			t.Fatal("o1 not sent")
		}
		if ok, _ := l.Sent(ctx, "o2"); ok {
			t.Fatal("o2 wrongly sent")
		}
	})
	t.Run("MarkSent is idempotent", func(t *testing.T) {
		l := mk(t, &fakeClock{t: time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)})
		if err := l.MarkSent(ctx, "o1"); err != nil {
			t.Fatal(err)
		}
		if err := l.MarkSent(ctx, "o1"); err != nil {
			t.Fatalf("second MarkSent: %v", err)
		}
	})
	t.Run("retained 90 days", func(t *testing.T) {
		clk := &fakeClock{t: time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)}
		l := mk(t, clk)
		_ = l.MarkSent(ctx, "o1")
		clk.Advance(89 * 24 * time.Hour)
		if ok, _ := l.Sent(ctx, "o1"); !ok {
			t.Fatal("entry gone before 90 days")
		}
		clk.Advance(2 * 24 * time.Hour)
		if ok, _ := l.Sent(ctx, "o1"); ok {
			t.Fatal("entry still present after 90 days")
		}
	})
}

func TestLedgerContract_Memory(t *testing.T) { // Scenarios: Kafka redelivery / Restart after send
	ledgerContract(t, func(_ *testing.T, clk *fakeClock) Ledger { return NewMemoryLedger(clk.Now) })
}

func TestLedgerContract_DuckDB(t *testing.T) { // Scenario: Restart after send (durable storage)
	ledgerContract(t, func(t *testing.T, clk *fakeClock) Ledger {
		ctx := context.Background()
		w, err := duckdb.Open(ctx, filepath.Join(t.TempDir(), "wh.duckdb"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = w.Close() })
		l, err := NewSQLLedger(ctx, w.DB(), clk.Now)
		if err != nil {
			t.Fatal(err)
		}
		return l
	})
}

func ledgerState(t *testing.T, l Ledger, orderID string) string {
	t.Helper()
	switch v := l.(type) {
	case *memoryLedger:
		return v.state(orderID)
	case *sqlLedger:
		var st string
		err := v.db.QueryRow(`SELECT state FROM ga4_relay_sent WHERE order_id = ?`, orderID).Scan(&st)
		if errors.Is(err, sql.ErrNoRows) {
			return ""
		}
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	t.Fatalf("unknown ledger %T", l)
	return ""
}

type ledgerMaker func(t *testing.T, clk *fakeClock) Ledger

func ledgerImpls(t *testing.T, fn func(t *testing.T, mk ledgerMaker)) {
	t.Run("memory", func(t *testing.T) {
		fn(t, func(_ *testing.T, clk *fakeClock) Ledger { return NewMemoryLedger(clk.Now) })
	})
	t.Run("duckdb", func(t *testing.T) {
		fn(t, func(t *testing.T, clk *fakeClock) Ledger {
			l, err := NewSQLLedger(context.Background(), openDB(t), clk.Now)
			if err != nil {
				t.Fatal(err)
			}
			return l
		})
	})
}

func TestLedgerClaimIsAtomic(t *testing.T) { // Scenario: Concurrent duplicates
	ledgerImpls(t, func(t *testing.T, mk ledgerMaker) {
		ctx := context.Background()
		l := mk(t, &fakeClock{t: time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)})
		const n = 16
		var wg sync.WaitGroup
		var mu sync.Mutex
		won := 0
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ok, err := l.Claim(ctx, "o1")
				if err != nil {
					t.Errorf("Claim: %v", err)
					return
				}
				if ok {
					mu.Lock()
					won++
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		if won != 1 {
			t.Fatalf("claims won = %d, want exactly 1", won)
		}
		if st := ledgerState(t, l, "o1"); st != "claimed" {
			t.Fatalf("state = %q, want claimed", st)
		}
		if ok, _ := l.Sent(ctx, "o1"); ok {
			t.Fatal("a claimed row must not read as sent")
		}
		if err := l.MarkSent(ctx, "o1"); err != nil {
			t.Fatal(err)
		}
		if st := ledgerState(t, l, "o1"); st != "sent" {
			t.Fatalf("state after MarkSent = %q, want sent", st)
		}
		if ok, _ := l.Claim(ctx, "o1"); ok {
			t.Fatal("a sent row must not be claimable")
		}
	})
}

func TestLedgerClaimOfExpiredRowSucceeds(t *testing.T) { // Scenario: An order already in the ledger is never sent (expiry)
	ledgerImpls(t, func(t *testing.T, mk ledgerMaker) {
		ctx := context.Background()
		clk := &fakeClock{t: time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)}
		l := mk(t, clk)
		if ok, err := l.Claim(ctx, "o1"); err != nil || !ok {
			t.Fatalf("first Claim = %v,%v", ok, err)
		}
		clk.Advance(89 * 24 * time.Hour)
		if ok, _ := l.Claim(ctx, "o1"); ok {
			t.Fatal("unexpired claim was claimable again")
		}
		clk.Advance(2 * 24 * time.Hour)
		if ok, err := l.Claim(ctx, "o1"); err != nil || !ok {
			t.Fatalf("Claim of an expired row = %v,%v, want true", ok, err)
		}
		if err := l.MarkSent(ctx, "o2"); err != nil {
			t.Fatal(err)
		}
		clk.Advance(91 * 24 * time.Hour)
		if ok, err := l.Claim(ctx, "o2"); err != nil || !ok {
			t.Fatalf("Claim of an expired sent row = %v,%v, want true", ok, err)
		}
	})
}

func TestLedgerReleaseDeletesOnlyClaimed(t *testing.T) { // Scenario: A dead-letter replay sends after a definite failure
	ledgerImpls(t, func(t *testing.T, mk ledgerMaker) {
		ctx := context.Background()
		l := mk(t, &fakeClock{t: time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)})
		if ok, _ := l.Claim(ctx, "o1"); !ok {
			t.Fatal("claim o1")
		}
		if err := l.Release(ctx, "o1"); err != nil {
			t.Fatal(err)
		}
		if st := ledgerState(t, l, "o1"); st != "" {
			t.Fatalf("state after Release = %q, want no row", st)
		}
		if ok, _ := l.Claim(ctx, "o1"); !ok {
			t.Fatal("a released order must be claimable")
		}
		if err := l.MarkSent(ctx, "o2"); err != nil {
			t.Fatal(err)
		}
		if err := l.Release(ctx, "o2"); err != nil {
			t.Fatal(err)
		}
		if st := ledgerState(t, l, "o2"); st != "sent" {
			t.Fatalf("Release changed a sent row: state = %q", st)
		}
		if err := l.Release(ctx, "never-claimed"); err != nil {
			t.Fatalf("Release of an unknown order: %v", err)
		}
	})
}

func TestLedgerUpgradeKeepsSentRows(t *testing.T) { // Scenario: An order already in the ledger is never sent (upgrade)
	ctx := context.Background()
	clk := &fakeClock{t: time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)}
	db := openDB(t)
	if _, err := db.ExecContext(ctx, `CREATE TABLE ga4_relay_sent (order_id VARCHAR PRIMARY KEY, expires_micros BIGINT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO ga4_relay_sent VALUES ('old', ?)`, clk.Now().Add(time.Hour).UnixMicro()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		l, err := NewSQLLedger(ctx, db, clk.Now)
		if err != nil {
			t.Fatalf("NewSQLLedger #%d: %v", i+1, err)
		}
		if ok, err := l.Sent(ctx, "old"); err != nil || !ok {
			t.Fatalf("Sent(old) = %v,%v, want true", ok, err)
		}
		if st := ledgerState(t, l, "old"); st != "sent" {
			t.Fatalf("state of an upgraded row = %q, want sent", st)
		}
		if ok, _ := l.Claim(ctx, "old"); ok {
			t.Fatal("an upgraded sent row must not be claimable")
		}
		if ok, _ := l.Claim(ctx, "fresh"); !ok && i == 0 {
			t.Fatal("a new order must be claimable after the upgrade")
		}
	}
}
