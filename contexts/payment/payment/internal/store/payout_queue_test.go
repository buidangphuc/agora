package store_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func TestListPayoutsByStatusPagesOldestFirst(t *testing.T) {
	pool := payoutPool(t)
	repo := store.NewPostgresWalletRepository(pool)
	base := time.Now().Add(-time.Hour).Truncate(time.Microsecond)
	offsets := map[string]time.Duration{"a": 3, "b": 1, "c": 1, "d": 2, "e": 4}
	for name, minutes := range offsets {
		p := payoutReq(payoutSeller, "k-"+name, 1000)
		p.ID = "p-" + name
		if _, err := requestPayout(pool, p); err != nil {
			t.Fatal(err)
		}
		mustExec(t, pool, `UPDATE payout_requests SET created_at = $1 WHERE id = $2`, base.Add(minutes*time.Minute), p.ID)
	}
	mustRequestPayout(t, pool, "k-resolved", 1000)
	mustExec(t, pool, `UPDATE payout_requests SET status = 4 WHERE idempotency_key = 'k-resolved'`)

	var got []string
	var after store.PayoutCursor
	for page := 0; page < 4; page++ {
		rows, total, err := repo.ListPayoutsByStatus(context.Background(), store.PayoutStatusPending, after, 2)
		if err != nil {
			t.Fatal(err)
		}
		if want := int64(5 - min(page, 1)); total != want {
			t.Fatalf("page %d total = %d, want %d", page, total, want)
		}
		if len(rows) == 0 {
			break
		}
		for _, p := range rows {
			got = append(got, p.ID)
		}
		last := rows[len(rows)-1]
		after = store.PayoutCursor{CreatedAt: last.CreatedAt, ID: last.ID}
		if page == 0 {
			if _, err := resolvePayout(pool, rows[0].ID, store.PayoutStatusCompleted); err != nil {
				t.Fatal(err)
			}
		}
	}
	if want := "p-b,p-c,p-d,p-a,p-e"; strings.Join(got, ",") != want {
		t.Fatalf("pages = %v, want %s", got, want)
	}
}

func TestSellerFundsMatchesTheResolveRule(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		now := time.Now()
		hold := store.Holdback{Window: window, Now: now}
		creditAt(t, s, "covered", "o-1", 500, now.Add(-30*24*time.Hour))
		refunded := creditAt(t, s, "held", "o-2", 100, now.Add(-30*24*time.Hour))
		if err := payout(s, "held", 100, now, window); err != nil {
			t.Fatal(err)
		}
		if _, err := rpcRefund(ctx, s, refunded.ID, "r-1", 100); err != nil {
			t.Fatal(err)
		}
		creditAt(t, s, "held", "o-3", 200, now.Add(-time.Minute))

		funds, err := s.ledger.SellerFunds(ctx, []string{"covered", "held", "unknown"}, hold)
		if err != nil {
			t.Fatal(err)
		}
		for seller, want := range map[string]string{
			"covered": "balance 500 held 0 short false",
			"held":    "balance 100 held 200 short true",
			"unknown": "balance 0 held 0 short false",
		} {
			f := funds[seller]
			if got := fmt.Sprintf("balance %d held %d short %t", f.Balance, f.Held, f.Short()); got != want {
				t.Errorf("%s = %s, want %s", seller, got, want)
			}
		}
		off, err := s.ledger.SellerFunds(ctx, []string{"held"}, store.Holdback{Now: now})
		if err != nil || off["held"].Held != 0 {
			t.Errorf("held without a hold window = %+v err=%v, want 0", off["held"], err)
		}
	})
}
