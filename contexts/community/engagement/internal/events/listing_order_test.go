package events_test

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

func withoutTime(t *testing.T, raw []byte) []byte {
	t.Helper()
	env := envelopeOfRecord(t, raw)
	env = &eventsv1.EventEnvelope{EventId: env.GetEventId(), Type: env.GetType(), Payload: env.GetPayload()}
	b, err := proto.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestReplayAfterDeleteKeepsTheFeedEmpty(t *testing.T) {
	r, h := listingSetup(t)
	publish := changed(t, "l1", "seller", published, created, t0)
	handle(t, h, publish)
	handle(t, h, changed(t, "l1", "seller", published, deleted, t0.Add(time.Hour)))
	handle(t, h, publish)
	if got := feed(t, r, "buyer"); len(got) != 0 {
		t.Fatalf("feed after the replay = %v, want empty", got)
	}
	handle(t, h, changed(t, "l1", "seller", published, updated, t0.Add(2*time.Hour)))
	if got := feed(t, r, "buyer"); len(got) != 1 {
		t.Fatalf("feed after a later publish = %v, want [l1]", got)
	}
}

func TestOldRemovalKeepsTheListing(t *testing.T) {
	r, h := listingSetup(t)
	handle(t, h, changed(t, "l1", "seller", published, updated, t0.Add(time.Hour)))
	handle(t, h, changed(t, "l1", "seller", draft, updated, t0))
	handle(t, h, changed(t, "l1", "seller", published, deleted, t0))
	handle(t, h, envelopeOf(t, "evt-st", statusType, &listingv1.ListingStatusChanged{
		ListingId: "l1", Status: listingv1.ListingStatus_LISTING_STATUS_REJECTED,
	}, t0))
	if got := feed(t, r, "buyer"); len(got) != 1 || got[0] != "l1" {
		t.Fatalf("feed = %v, want [l1]", got)
	}
}

func TestEventWithoutATime(t *testing.T) {
	r, h := listingSetup(t)
	publish := changed(t, "l1", "seller", published, created, t0)
	handle(t, h, withoutTime(t, publish))
	if got := feed(t, r, "buyer"); len(got) != 1 {
		t.Fatalf("feed of a new listing without a time = %v, want [l1]", got)
	}
	handle(t, h, changed(t, "l1", "seller", published, deleted, t0))
	handle(t, h, withoutTime(t, publish))
	if got := feed(t, r, "buyer"); len(got) != 0 {
		t.Fatalf("feed after an event without a time = %v, want empty", got)
	}
}
