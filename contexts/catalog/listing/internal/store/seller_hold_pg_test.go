package store_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

func TestTheHeldMarkFollowsTheAccount(t *testing.T) {
	_, pool := newPGRepo(t.Context(), t)
	w := store.NewPgTxWriter(pool, newOutboxStore(t, pool))
	var seen []store.Listing
	held := func() bool {
		var v bool
		if err := pool.QueryRow(t.Context(), `SELECT account_held FROM seller_status_applied WHERE user_id = 'seller-1'`).Scan(&v); err != nil {
			t.Fatalf("read account_held: %v", err)
		}
		return v
	}

	if _, err := w.HoldSellerListings(t.Context(), "seller-1", newID(), holdT0, holdEnqueue(&seen)); err != nil {
		t.Fatal(err)
	}
	if !held() {
		t.Fatal("account_held = false after a ban")
	}
	if _, err := w.RestoreSellerListings(t.Context(), "seller-1", newID(), holdT0.Add(time.Hour), holdEnqueue(&seen)); err != nil {
		t.Fatal(err)
	}
	if held() {
		t.Fatal("account_held = true after a restore")
	}
	if _, err := w.HoldSellerListings(t.Context(), "seller-1", newID(), holdT0.Add(time.Minute), holdEnqueue(&seen)); err != nil {
		t.Fatal(err)
	}
	if held() {
		t.Fatal("account_held = true after an older event")
	}
}
