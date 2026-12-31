package store_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/events"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
)

func resentListings(t *testing.T, pool *pgxpool.Pool) (map[string][]*listingv1.Listing, int) {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT payload FROM outbox_events ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out, ids := map[string][]*listingv1.Listing{}, map[string]bool{}
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var env eventsv1.EventEnvelope
		var changed listingv1.ListingChanged
		if err := proto.Unmarshal(raw, &env); err != nil {
			t.Fatal(err)
		}
		if err := proto.Unmarshal(env.GetPayload(), &changed); err != nil {
			t.Fatal(err)
		}
		if changed.GetChangeType() != listingv1.ChangeType_CHANGE_TYPE_UPDATED {
			t.Fatalf("change type = %v, want UPDATED", changed.GetChangeType())
		}
		ids[env.GetEventId()] = true
		l := changed.GetListing()
		out[l.GetId()] = append(out[l.GetId()], l)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out, len(ids)
}

func TestResendSendsEveryListing(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	w := store.NewPgTxWriter(pool, newOutboxStore(t, pool))
	storetest.SeedShops(t, pool, "seller-1")
	statuses := []store.ListingStatus{"draft", "published", "rejected", "banned", "pending_review", "held"}
	for i := range 205 {
		if _, err := repo.Create(t.Context(), store.Listing{
			ID: fmt.Sprintf("l-%03d", i), Title: "t", Currency: "VND", SellerID: "seller-1",
			Status: statuses[i%len(statuses)], Stock: 2,
			Variants: []store.Variant{{Name: "v", SKU: fmt.Sprintf("sku-%d", i), Price: 1, Stock: 1}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	before := listingRows(t, pool)

	for run := 1; run <= 2; run++ {
		n, err := w.Resend(t.Context(), events.EnqueueChanged())
		if err != nil || n != 205 {
			t.Fatalf("run %d: n = %d, err = %v", run, n, err)
		}
		sent, ids := resentListings(t, pool)
		if len(sent) != 205 || ids != 205*run {
			t.Fatalf("run %d: %d listings and %d event ids", run, len(sent), ids)
		}
		for id, got := range sent {
			if len(got) != run || got[run-1].GetShopId() != "shop-seller-1" || len(got[run-1].GetVariants()) != 1 {
				t.Fatalf("run %d: %s sent %d times, last %v", run, id, len(got), got[len(got)-1])
			}
		}
	}
	if after := listingRows(t, pool); after != before {
		t.Fatalf("listings changed by the resend: %s -> %s", before, after)
	}
}

func listingRows(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var digest string
	if err := pool.QueryRow(t.Context(), `SELECT md5(string_agg(l::text, ',' ORDER BY id)) FROM listings l`).Scan(&digest); err != nil {
		t.Fatal(err)
	}
	return digest
}

func TestAChangeDuringTheResendWinsOverTheSnapshot(t *testing.T) {
	for name, change := range map[string]string{
		"listing": `UPDATE listings SET stock = 9 WHERE id = 'l-1'`,
		"variant": `UPDATE listing_variants SET stock = 9 WHERE listing_id = 'l-1'`,
	} {
		t.Run(name, func(t *testing.T) {
			repo, pool := newPGRepo(t.Context(), t)
			w := store.NewPgTxWriter(pool, newOutboxStore(t, pool))
			storetest.SeedShops(t, pool, "seller-1")
			if _, err := repo.Create(t.Context(), store.Listing{
				ID: "l-1", Title: "t", Currency: "VND", SellerID: "seller-1", Status: "published", Stock: 1,
				Variants: []store.Variant{{Name: "v", SKU: "sku", Price: 1, Stock: 1}},
			}); err != nil {
				t.Fatal(err)
			}
			tx, err := pool.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(context.Background()) }()
			if _, err := tx.Exec(t.Context(), change); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				_, err := w.Resend(t.Context(), events.EnqueueChanged())
				done <- err
			}()
			select {
			case err := <-done:
				t.Fatalf("the resend did not wait for the open change: %v", err)
			case <-time.After(500 * time.Millisecond):
			}
			if err := tx.Commit(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			sent, _ := resentListings(t, pool)
			got := sent["l-1"][0]
			stock := got.GetStock()
			if name == "variant" {
				stock = got.GetVariants()[0].GetStock()
			}
			if stock != 9 {
				t.Fatalf("resent stock = %d, want 9", stock)
			}
		})
	}
}
