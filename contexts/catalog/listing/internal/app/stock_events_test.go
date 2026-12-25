package app_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type announcedStock struct {
	base    int32
	variant string
	stock   int32
}

func TestRunAnnouncesEveryStockChangeOnListingEvents(t *testing.T) {
	url := migratedURL(t)
	pool := openPool(t, url)
	seedListing(t, pool, store.Listing{
		ID: "L-sale", Title: "t", Currency: "VND", Status: "published", SellerID: "seller-a", Stock: 10,
		Variants: []store.Variant{{ID: "V-red", Name: "red", Stock: 6}, {ID: "V-blue", Name: "blue", Stock: 4}},
	})
	seedListing(t, pool, store.Listing{ID: "L-expired", Title: "t", Currency: "VND", Status: "published", SellerID: "seller-a", Stock: 5})
	if err := store.NewPostgresListingRepository(pool).ReserveStockIdempotent(t.Context(), "r-expired", "L-expired", "", 2, time.Now().Add(-time.Minute)); err != nil {
		t.Fatalf("seed expired reservation: %v", err)
	}

	brokers := testkit.Redpanda(t)
	r := start(t, domainSettings(testkit.FreePort(t), url, brokers))
	waitServing(t, r)
	client := listingv1.NewListingServiceClient(r.conn)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	ctx = principal(ctx, "service-order", "service", "listing.write")
	reserve := func(id, variant string, quantity int32) {
		t.Helper()
		resp, err := client.ReserveStock(ctx, &listingv1.ReserveStockRequest{ReservationId: id, ListingId: "L-sale", VariantId: variant, Quantity: quantity})
		if err != nil || !resp.GetSuccess() {
			t.Fatalf("reserve %s: %v, %v", id, resp, err)
		}
	}
	release := func(id string) {
		t.Helper()
		if _, err := client.ReleaseStock(ctx, &listingv1.ReleaseStockRequest{ReservationId: id}); err != nil {
			t.Fatalf("release %s: %v", id, err)
		}
	}
	reserve("r-base", "", 2)
	reserve("r-base", "", 2)
	reserve("r-red", "V-red", 1)
	release("r-base")
	release("r-base")
	release("r-red")

	testkit.Eventually(t, 30*time.Second, func() bool {
		var st string
		err := pool.QueryRow(t.Context(), `SELECT status FROM reservations WHERE reservation_id = 'r-expired'`).Scan(&st)
		return err == nil && st == "released"
	})
	want := map[string][]announcedStock{
		"L-sale":    {{base: 8}, {base: 8, variant: "V-red", stock: 5}, {base: 10}, {base: 10, variant: "V-red", stock: 6}},
		"L-expired": {{base: 5}},
	}

	var written int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM outbox_events`).Scan(&written); err != nil {
		t.Fatalf("count outbox: %v", err)
	}
	if written != 5 {
		t.Fatalf("outbox holds %d events, want 5: one for each real stock change", written)
	}
	got := map[string][]announcedStock{}
	for _, rec := range testkit.ReadAll(t, brokers, listingTopic, written, 60*time.Second) {
		var env eventsv1.EventEnvelope
		if err := proto.Unmarshal(rec.Value, &env); err != nil {
			t.Fatalf("envelope: %v", err)
		}
		if env.GetType() != "platform.listing.v1.ListingStockChanged" || env.GetOccurredAt() == nil {
			t.Fatalf("record type %q occurred_at %v, want a stamped ListingStockChanged", env.GetType(), env.GetOccurredAt())
		}
		var ev listingv1.ListingStockChanged
		if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
			t.Fatalf("payload: %v", err)
		}
		if string(rec.Key) != ev.GetListingId() {
			t.Fatalf("record key %q, want listing id %q", rec.Key, ev.GetListingId())
		}
		a := announcedStock{base: ev.GetStock()}
		if len(ev.GetVariants()) > 1 {
			t.Fatalf("event carries %d variants, want only the changed one", len(ev.GetVariants()))
		}
		for _, v := range ev.GetVariants() {
			a.variant, a.stock = v.GetId(), v.GetStock()
		}
		got[ev.GetListingId()] = append(got[ev.GetListingId()], a)
	}
	for id, changes := range want {
		if len(got[id]) != len(changes) {
			t.Fatalf("%s announced %+v, want %+v", id, got[id], changes)
		}
		for i := range changes {
			if got[id][i] != changes[i] {
				t.Errorf("%s change %d announced %+v, want %+v", id, i, got[id][i], changes[i])
			}
		}
	}
}
