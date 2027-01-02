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
		ReasonCode: "OTHER",
		OrderID:    "order-1", ClaimantID: "buyer-1", DefendantID: "seller-1", Reason: "broken", ReturnID: "return-1",
	})
	if err != nil {
		t.Fatalf("CreateDispute: %v", err)
	}
	ruled := dispute
	ruled.Status = store.DisputeStatusResolved
	ruled.Ruling = engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR
	if _, err := disputes.UpdateDispute(admin, ruled, dispute.Status, "admin-1"); err != nil {
		t.Fatalf("UpdateDispute: %v", err)
	}

	testkit.Eventually(t, 30*time.Second, func() bool {
		var published, other int
		if err := pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status = 'published'), count(*) FILTER (WHERE status <> 'published')
			FROM engagement_outbox_events`).Scan(&published, &other); err != nil {
			t.Fatal(err)
		}
		return published == 4 && other == 0
	})
	r.stop(t)
	testkit.Produce(t, brokers, s.Events.EventsTopic, "end", nil)

	want := map[string]string{
		"platform.engagement.v1.SellerFollowed": "seller-1",
		"platform.engagement.v1.FavoriteAdded":  "listing-1",
		"platform.engagement.v1.DisputeChanged": "order-1",
	}
	const total = 4
	records := testkit.ReadAll(t, brokers, s.Events.EventsTopic, total+1, 30*time.Second)
	if last := records[total]; string(last.Key) != "end" {
		t.Fatalf("the topic holds more than %d facts", total)
	}
	ids, seen := map[string]bool{}, map[string]bool{}
	for _, rec := range records[:total] {
		env := &eventsv1.EventEnvelope{}
		if err := proto.Unmarshal(rec.Value, env); err != nil {
			t.Fatal(err)
		}
		if key, known := want[env.GetType()]; !known || string(rec.Key) != key {
			t.Errorf("fact %s has the key %q, want %q", env.GetType(), rec.Key, key)
		}
		seen[env.GetType()] = true
		ids[env.GetEventId()] = true
	}
	if len(seen) != len(want) || len(ids) != total {
		t.Errorf("seen facts %v, distinct event ids %d, want all of %v and %d ids", seen, len(ids), want, total)
	}
}
