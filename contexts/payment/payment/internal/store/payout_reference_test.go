package store_test

import (
	"context"
	"testing"
)

func TestPayoutLedgerReferencesAreStableAndDistinctPerSellerAndKey(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		releasedSaleOf(t, s, "seller-a", "o-a", 1000)
		releasedSaleOf(t, s, "seller-b", "o-b", 1000)
		seen := map[string]bool{}
		for _, r := range [][2]string{{"seller-a", "k-1"}, {"seller-b", "k-1"}, {"seller-a", "k-2"}} {
			p, err := s.wallets.RequestPayoutTx(ctx, payoutReq(r[0], r[1], 10))
			if err != nil {
				t.Fatal(err)
			}
			again, err := s.wallets.RequestPayoutTx(ctx, payoutReq(r[0], r[1], 10))
			if err != nil || again.ID != p.ID {
				t.Fatalf("%v: replay = %q, %v, want %q", r, again.ID, err, p.ID)
			}
			if seen[p.ID] {
				t.Fatalf("%v shares a payout", r)
			}
			seen[p.ID] = true
		}
		for seller, want := range map[string]int64{"seller-a": 980, "seller-b": 990} {
			if got, err := s.ledger.Balance(ctx, seller); err != nil || got != want {
				t.Errorf("balance of %s = %d, %v, want %d", seller, got, err, want)
			}
		}
	})
}
