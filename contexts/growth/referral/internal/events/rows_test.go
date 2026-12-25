package events_test

import (
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/events"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

func TestReferralEventsHaveFixedIdsAndCarryTheBusinessTime(t *testing.T) {
	attributed, attributedErr := events.Attributed("bob", "alice", t0)
	rejected, rejectedErr := events.Rejected("bob", referralv1.ReferralRejectReason_REFERRAL_REJECT_REASON_SELF_REFERRAL, t0)
	released, releasedErr := events.Released("rwd_1", "alice", "bob", 10000, t0)
	at := timestamppb.New(t0)
	for name, tc := range map[string]struct {
		row     outbox.Row
		err     error
		id      string
		payload proto.Message
	}{
		"ReferralAttributed": {attributed, attributedErr, "44470fc1-474c-527b-9c23-7976d9c48e58",
			&referralv1.ReferralAttributed{RefereeId: "bob", ReferrerId: "alice", AttributedAt: at}},
		"ReferralRejected": {rejected, rejectedErr, "34e9333e-2edf-58f1-a5c8-3242e1c17442",
			&referralv1.ReferralRejected{RefereeId: "bob", Reason: referralv1.ReferralRejectReason_REFERRAL_REJECT_REASON_SELF_REFERRAL}},
		"ReferralRewardReleased": {released, releasedErr, "23b1d778-001e-543b-92df-aed7702db88b",
			&referralv1.ReferralRewardReleased{RewardId: "rwd_1", ReferrerId: "alice", RefereeId: "bob", AmountXu: 10000, ReleasedAt: at}},
	} {
		if tc.err != nil {
			t.Fatalf("%s: %v", name, tc.err)
		}
		if tc.row.EventID != tc.id || tc.row.AggregateID != "bob" || tc.row.EventType != "platform.referral.v1."+name {
			t.Errorf("%s: row id %s, aggregate %s, type %s; want id %s of bob", name, tc.row.EventID, tc.row.AggregateID, tc.row.EventType, tc.id)
		}
		var env eventsv1.EventEnvelope
		if err := proto.Unmarshal(tc.row.Payload, &env); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if env.GetEventId() != tc.id || env.GetType() != tc.row.EventType || !proto.Equal(env.GetOccurredAt(), at) {
			t.Errorf("%s: envelope id %s, type %s, occurred_at %v; want id %s at %v", name, env.GetEventId(), env.GetType(), env.GetOccurredAt(), tc.id, at)
		}
		got := tc.payload.ProtoReflect().New().Interface()
		if err := proto.Unmarshal(env.GetPayload(), got); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !proto.Equal(got, tc.payload) {
			t.Errorf("%s: payload = %v, want %v", name, got, tc.payload)
		}
	}
}
