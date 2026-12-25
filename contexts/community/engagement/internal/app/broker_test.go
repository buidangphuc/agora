package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/app"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheRunningServicePublishesEachFactOnceToItsTopic(t *testing.T) {
	url := migratedURL(t)
	brokers := testkit.Redpanda(t)
	s := engSettings(testkit.FreePort(t), url, brokers)
	r := start(t, s, app.Options{})
	waitServing(t, r)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	client := engagementv1.NewEngagementServiceClient(r.conn)
	if _, err := client.FollowSeller(asBuyer(ctx, "buyer-1"), &engagementv1.FollowSellerRequest{SellerId: "seller-1"}); err != nil {
		t.Fatalf("FollowSeller: %v", err)
	}
	if _, err := client.AddFavorite(asBuyer(ctx, "buyer-1"), &engagementv1.AddFavoriteRequest{ListingId: "listing-1"}); err != nil {
		t.Fatalf("AddFavorite: %v", err)
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	facts, err := outbox.NewStore(pool, "engagement_outbox_events")
	if err != nil {
		t.Fatal(err)
	}
	disputes := store.NewPostgresDisputeRepository(pool, facts)
	admin := auth.WithPrincipal(ctx, auth.Principal{ID: "admin-1", Type: auth.TypeUser, Scopes: []string{"admin"}})
	dispute, err := disputes.CreateDispute(admin, store.Dispute{
		OrderID: "order-1", ClaimantID: "buyer-1", DefendantID: "seller-1", Reason: "broken", ReturnID: "return-1",
	})
	if err != nil {
		t.Fatalf("CreateDispute: %v", err)
	}
	ruled := dispute
	ruled.Status = store.DisputeStatusResolved
	ruled.Ruling = engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR
	if _, err := disputes.ResolveWithEvent(admin, ruled, dispute.Status, &engagementv1.DisputeResolved{
		DisputeId: dispute.ID, OrderId: "order-1", ReturnId: "return-1", Ruling: ruled.Ruling,
	}); err != nil {
		t.Fatalf("ResolveWithEvent: %v", err)
	}

	testkit.Eventually(t, 30*time.Second, func() bool {
		var published, other int
		if err := pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status = 'published'), count(*) FILTER (WHERE status <> 'published')
			FROM engagement_outbox_events`).Scan(&published, &other); err != nil {
			t.Fatal(err)
		}
		return published == 3 && other == 0
	})
	r.stop(t)
	testkit.Produce(t, brokers, s.Events.EventsTopic, "end", nil)

	want := map[string]string{
		"platform.engagement.v1.SellerFollowed":  "seller-1",
		"platform.engagement.v1.FavoriteAdded":   "listing-1",
		"platform.engagement.v1.DisputeResolved": dispute.ID,
	}
	records := testkit.ReadAll(t, brokers, s.Events.EventsTopic, len(want)+1, 30*time.Second)
	if last := records[len(want)]; string(last.Key) != "end" {
		t.Fatalf("the topic holds more than %d facts", len(want))
	}
	ids := map[string]bool{}
	for _, rec := range records[:len(want)] {
		env := &eventsv1.EventEnvelope{}
		if err := proto.Unmarshal(rec.Value, env); err != nil {
			t.Fatal(err)
		}
		if key, known := want[env.GetType()]; !known || string(rec.Key) != key {
			t.Errorf("fact %s has the key %q, want %q", env.GetType(), rec.Key, key)
		}
		delete(want, env.GetType())
		ids[env.GetEventId()] = true
	}
	if len(want) != 0 || len(ids) != 3 {
		t.Errorf("missing facts %v, distinct event ids %d, want all 3", want, len(ids))
	}
}
