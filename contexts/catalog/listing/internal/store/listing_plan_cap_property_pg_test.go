package store_test

import (
	"errors"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

func TestProperty_CreateSucceedsExactlyWhileStoredListingsOfEveryStatusAreBelowTheCap_Postgres(t *testing.T) {
	limitRapid(t, 60, 25)
	repo, pool := newPGRepo(t.Context(), t)
	writer := modWriter(t, pool)
	sellers := []string{"seller-a", "seller-b"}
	for _, seller := range sellers {
		seedShopCopy(t, pool, seller)
	}
	changedAt := time.Now().UTC().Truncate(time.Second)

	held := map[string]bool{}

	rapid.Check(t, func(rt *rapid.T) {
		ctx := t.Context()
		if _, err := pool.Exec(ctx, `DELETE FROM listings`); err != nil {
			rt.Fatalf("clear listings: %v", err)
		}
		owned := map[string][]string{}
		pick := func(rt *rapid.T) (string, int) {
			seller := rapid.SampledFrom(sellers).Draw(rt, "seller")
			if len(owned[seller]) == 0 {
				rt.Skip("seller has no listing")
			}
			return seller, rapid.IntRange(0, len(owned[seller])-1).Draw(rt, "listing")
		}

		rt.Repeat(map[string]func(*rapid.T){
			"create": func(rt *rapid.T) {
				seller := rapid.SampledFrom(sellers).Draw(rt, "seller")
				limit := rapid.Int64Range(-1, 5).Draw(rt, "cap")
				l := store.Listing{
					ID: newID(), Title: "x", Currency: "VND", SellerID: seller,
					Status: store.ListingStatus(rapid.SampledFrom([]string{"draft", "published", "pending_review"}).Draw(rt, "status")),
				}
				var want error
				if l.Status == "published" && held[seller] {
					want = store.ErrShopNotSelling
				}
				if limit != -1 && int64(len(owned[seller])) >= limit {
					want = store.ErrListingCapReached
				}
				if _, err := writer.CreateCappedTx(ctx, l, limit, capEvent); !errors.Is(err, want) {
					rt.Fatalf("create with cap %d and %d stored listings = %v, want %v", limit, len(owned[seller]), err, want)
				}
				if want == nil {
					owned[seller] = append(owned[seller], l.ID)
				}
			},
			"delete": func(rt *rapid.T) {
				seller, i := pick(rt)
				id := owned[seller][i]
				if _, err := repo.Delete(ctx, id); err != nil {
					rt.Fatalf("delete: %v", err)
				}
				owned[seller] = append(owned[seller][:i:i], owned[seller][i+1:]...)
			},
			"moderate": func(rt *rapid.T) {
				seller, i := pick(rt)
				id := owned[seller][i]
				l, err := repo.Get(ctx, id)
				if err != nil {
					rt.Fatalf("get: %v", err)
				}
				decision := store.ModerationUpdate{
					ToStatus:   store.ListingStatus(rapid.SampledFrom([]string{"published", "rejected", "banned"}).Draw(rt, "decision")),
					ReasonCode: "other", DecidedAt: changedAt,
				}
				if _, err := writer.ModerateTx(ctx, id, l.Status, l.UpdatedAt, decision, modEv(id)); err != nil {
					rt.Fatalf("moderate: %v", err)
				}
			},
			"hold": func(rt *rapid.T) {
				seller := rapid.SampledFrom(sellers).Draw(rt, "seller")
				changedAt = changedAt.Add(time.Second)
				if _, err := writer.HoldSellerListings(ctx, seller, newID(), changedAt, capEvent); err != nil {
					rt.Fatalf("hold: %v", err)
				}
				held[seller] = true
			},
			"restore": func(rt *rapid.T) {
				seller := rapid.SampledFrom(sellers).Draw(rt, "seller")
				changedAt = changedAt.Add(time.Second)
				if _, err := writer.RestoreSellerListings(ctx, seller, newID(), changedAt, capEvent); err != nil {
					rt.Fatalf("restore: %v", err)
				}
				held[seller] = false
			},
			"": func(rt *rapid.T) {
				for _, seller := range sellers {
					if n, err := repo.CountBySeller(ctx, seller); err != nil || n != int64(len(owned[seller])) {
						rt.Fatalf("stored listings of %s = %d (%v), want %d", seller, n, err, len(owned[seller]))
					}
				}
			},
		})
	})
}
