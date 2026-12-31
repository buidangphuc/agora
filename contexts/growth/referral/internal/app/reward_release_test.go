package app_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

func releasedRewards(t *testing.T, brokers string, records int) map[string][]*referralv1.ReferralRewardReleased {
	t.Helper()
	out := map[string][]*referralv1.ReferralRewardReleased{}
	for _, rec := range testkit.ReadAll(t, brokers, "referral.events", records, 30*time.Second) {
		var env eventsv1.EventEnvelope
		if err := proto.Unmarshal(rec.Value, &env); err != nil {
			t.Fatal(err)
		}
		if env.GetType() != "platform.referral.v1.ReferralRewardReleased" {
			continue
		}
		var ev referralv1.ReferralRewardReleased
		if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
			t.Fatal(err)
		}
		out[ev.GetRefereeId()] = append(out[ev.GetRefereeId()], &ev)
	}
	return out
}

func TestAppReleasesADueRewardWithinTwiceTheInterval(t *testing.T) {
	const interval = time.Second
	url := testkit.MigratedDB(t).App
	brokers := testkit.Redpanda(t)
	s := withBrokers(settings(testkit.FreePort(t), "local", sdkconfig.Postgres{URL: url}), brokers)
	s.Referral.SweepInterval = interval
	r := startApp(t, s)
	waitServing(t, r)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	alice := principal(ctx, "alice")
	client := referralv1.NewReferralServiceClient(r.conn)
	summary := func() *referralv1.GetMyReferralResponse {
		got, err := client.GetMyReferral(alice, &referralv1.GetMyReferralRequest{})
		if err != nil {
			t.Fatalf("GetMyReferral: %v", err)
		}
		return got
	}

	created, err := client.CreateReferralCode(alice, &referralv1.CreateReferralCodeRequest{})
	if err != nil {
		t.Fatal(err)
	}
	register := func(user string) {
		before := summary().GetInvitedCount()
		testkit.Produce(t, brokers, "identity.events", user, envelopeBytes(t, "ev-"+user, "platform.identity.v1.UserRegistered",
			&identityv1.UserRegistered{UserId: user, ReferralCode: created.GetCode(), RegisteredAt: timestamppb.Now()}))
		testkit.Eventually(t, 60*time.Second, func() bool { return summary().GetInvitedCount() == before+1 })
	}
	complete := func(order, buyer string, windowEnd time.Time) {
		testkit.Produce(t, brokers, "order.events", order, envelopeBytes(t, "ev-"+order, "platform.order.v1.OrderCompleted",
			&orderv1.OrderCompleted{OrderId: order, BuyerId: buyer, SellerId: "s1", TotalAmount: 500000, CompletedAt: timestamppb.Now(), ReturnWindowEndsAt: timestamppb.New(windowEnd)}))
	}

	closed := func(order string) {
		testkit.Produce(t, brokers, "order.events", order, envelopeBytes(t, "rc-"+order, "platform.order.v1.OrderReturnsClosed",
			&orderv1.OrderReturnsClosed{OrderId: order, SellerId: "s1", ClosedAt: timestamppb.Now()}))
	}

	register("bob")
	due := time.Now().Add(8 * time.Second)
	complete("o1", "bob", due)
	testkit.Eventually(t, time.Until(due), func() bool { return summary().GetPendingXu() == 10000 })
	if got := summary(); got.GetReleasedXu() != 0 {
		t.Fatalf("released = %d xu inside the return window, want 0", got.GetReleasedXu())
	}

	time.Sleep(time.Until(due) + interval)
	if got := summary(); got.GetReleasedXu() != 0 {
		t.Fatalf("released = %d xu of an order that is not closed, want 0", got.GetReleasedXu())
	}
	closedAt := time.Now()
	closed("o1")

	testkit.Eventually(t, 30*time.Second, func() bool { return summary().GetReleasedXu() == 10000 })
	if got := summary(); got.GetPendingXu() != 0 || got.GetRewardsTotal() != 10000 {
		t.Errorf("summary = %v, want 0 pending and 10000 in total", got)
	}
	list, err := client.ListReferralRewards(alice, &referralv1.ListReferralRewardsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.GetRewards()) != 1 || list.GetRewards()[0].GetStatus() != referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_RELEASED || list.GetRewards()[0].GetAmount() != 10000 {
		t.Fatalf("rewards = %v, want one RELEASED reward of 10000", list.GetRewards())
	}

	register("carol")
	complete("o2", "carol", time.Now())
	closed("o2")
	testkit.Eventually(t, 30*time.Second, func() bool { return summary().GetReleasedXu() == 20000 })
	got := releasedRewards(t, brokers, 4)
	if len(got["bob"]) != 1 {
		t.Fatalf("ReferralRewardReleased events through bob = %v, want 1", got["bob"])
	}
	ev := got["bob"][0]
	if ev.GetReferrerId() != "alice" || ev.GetAmountXu() != 10000 || ev.GetRewardId() != list.GetRewards()[0].GetId() {
		t.Errorf("event = %v, want the 10000 xu reward of alice", ev)
	}
	if late := ev.GetReleasedAt().AsTime().Sub(closedAt); late < 0 || late > 2*interval {
		t.Errorf("released %v after the closing, want between 0 and %v", late, 2*interval)
	}
}
