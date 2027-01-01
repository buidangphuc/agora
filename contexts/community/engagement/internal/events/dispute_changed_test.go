package events_test

import (
	"bytes"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/events"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func disputeChange(status, previous engagementv1.DisputeStatus, version int32) *engagementv1.DisputeChanged {
	at := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC).Add(time.Duration(version) * time.Hour)
	c := &engagementv1.DisputeChanged{
		DisputeId: "dispute-1", OrderId: "order-7", ReturnId: "return-7",
		Status: status, PreviousStatus: previous, Version: version, ChangedAt: timestamppb.New(at),
	}
	if status != engagementv1.DisputeStatus_DISPUTE_STATUS_OPEN {
		c.ResolverId = "staff-1"
	}
	return c
}

func TestTheChangesOfADisputeMatchTheGoldenFiles(t *testing.T) {
	const (
		open     = engagementv1.DisputeStatus_DISPUTE_STATUS_OPEN
		looking  = engagementv1.DisputeStatus_DISPUTE_STATUS_INVESTIGATING
		resolved = engagementv1.DisputeStatus_DISPUTE_STATUS_RESOLVED
		rejected = engagementv1.DisputeStatus_DISPUTE_STATUS_REJECTED
		forBuyer = engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR
		forShop  = engagementv1.DisputeRuling_DISPUTE_RULING_SELLER_FAVOUR
	)
	opened := func() *engagementv1.DisputeChanged {
		return disputeChange(open, engagementv1.DisputeStatus_DISPUTE_STATUS_UNSPECIFIED, 1)
	}
	ruled := func(ruling engagementv1.DisputeRuling, awarded int64, whole bool) *engagementv1.DisputeChanged {
		c := disputeChange(resolved, looking, 3)
		c.Ruling, c.AwardedValue, c.WholeAward = ruling, awarded, whole
		return c
	}
	for name, c := range map[string]*engagementv1.DisputeChanged{
		"opened":           opened(),
		"investigating":    disputeChange(looking, open, 2),
		"ruled_part":       ruled(forBuyer, 50000, false),
		"ruled_whole":      ruled(forBuyer, 120000, true),
		"ruled_for_seller": ruled(forShop, 0, false),
		"rejected":         disputeChange(rejected, open, 2),
	} {
		t.Run(name, func(t *testing.T) {
			row, err := events.DisputeChangedRow(userCtx("buyer-1"), c)
			if err != nil {
				t.Fatal(err)
			}
			if row.AggregateID != "order-7" || bytes.Contains(row.Payload, []byte("buyer-1")) {
				t.Errorf("key %q, or the envelope names the buyer", row.AggregateID)
			}
			testkit.MatchGoldenEvent(t, "testdata/dispute_changed_"+name+".golden.json", row.Payload, &eventsv1.EventEnvelope{}, &engagementv1.DisputeChanged{})
		})
	}
	for name, drop := range map[string]func(*engagementv1.DisputeChanged){
		"version": func(c *engagementv1.DisputeChanged) { c.Version = 0 },
		"order":   func(c *engagementv1.DisputeChanged) { c.OrderId = "" },
		"return":  func(c *engagementv1.DisputeChanged) { c.ReturnId = "" },
	} {
		c := proto.CloneOf(opened())
		drop(c)
		if _, err := events.DisputeChangedRow(userCtx("buyer-1"), c); err == nil {
			t.Errorf("an event without a %s was built", name)
		}
	}
}
