package app_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

func TestAppRewardsCompletedOrdersOnceAndDeadLettersMalformedOnes(t *testing.T) {
	url := testkit.Schema(t, testkit.SharedPostgres(t))
	brokers := testkit.Redpanda(t)
	if err := migrate.Up(context.Background(), url, store.Migrations()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	r := startApp(t, withBrokers(settings(testkit.FreePort(t), "local", sdkconfig.Postgres{URL: url}), brokers))
	waitServing(t, r)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	client := referralv1.NewReferralServiceClient(r.conn)
	created, err := client.CreateReferralCode(principal(ctx, "alice"), &referralv1.CreateReferralCodeRequest{})
	if err != nil {
		t.Fatalf("CreateReferralCode: %v", err)
	}
	for _, user := range []string{"bob", "carol", "dave"} {
		testkit.Produce(t, brokers, "identity.events", "users", envelopeBytes(t, "ur-"+user, "platform.identity.v1.UserRegistered",
			&identityv1.UserRegistered{UserId: user, ReferralCode: created.GetCode(), RegisteredAt: timestamppb.Now()}))
	}
	if got := testkit.ReadAll(t, brokers, "referral.events", 3, 30*time.Second); len(got) != 3 {
		t.Fatalf("attributions = %d, want 3", len(got))
	}

	order := func(value []byte) { testkit.Produce(t, brokers, "order.events", "orders", value) }
	completed := func(buyer string, windowEnds time.Time) []byte {
		return envelopeBytes(t, "oc-"+buyer, "platform.order.v1.OrderCompleted", &orderv1.OrderCompleted{
			OrderId: "o-" + buyer, BuyerId: buyer, TotalAmount: 500000, CompletedAt: timestamppb.Now(), ReturnWindowEndsAt: timestamppb.New(windowEnds),
		})
	}
	past, future := time.Now().Add(-time.Minute), time.Now().Add(24*time.Hour)
	malformed, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "oc-bad", Type: "platform.order.v1.OrderCompleted", Payload: []byte{0xff, 0xff, 0xff}})
	if err != nil {
		t.Fatal(err)
	}
	order(malformed)
	order(completed("dave", future))
	order(envelopeBytes(t, "rr-dave", "platform.order.v1.ReturnRequested", &orderv1.ReturnRequested{OrderId: "o-dave", BuyerId: "dave"}))
	order(completed("bob", past))
	order(completed("bob", past))
	order(completed("carol", past.Add(time.Second)))

	paid := map[string]int64{}
	for _, rec := range testkit.ReadAll(t, brokers, "referral.events", 5, 30*time.Second) {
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
		if string(rec.Key) != ev.GetRefereeId() || ev.GetReferrerId() != "alice" {
			t.Fatalf("release %v is keyed by %q, want its referee and alice as referrer", &ev, rec.Key)
		}
		paid[ev.GetRefereeId()] += ev.GetAmountXu()
	}
	if len(paid) != 2 || paid["bob"] != 10000 || paid["carol"] != 10000 {
		t.Fatalf("released = %v, want 10000 once for bob and for carol", paid)
	}
	mine, err := client.GetMyReferral(principal(ctx, "alice"), &referralv1.GetMyReferralRequest{})
	if err != nil {
		t.Fatalf("GetMyReferral: %v", err)
	}
	if mine.GetPendingXu() != 0 || mine.GetReleasedXu() != 20000 {
		t.Fatalf("mine = %v, want the returned order of dave void and 20000 released", mine)
	}
	if dead := testkit.ReadAll(t, brokers, "order.events.referral.dlq", 1, 30*time.Second); len(dead) != 1 || string(dead[0].Value) != string(malformed) {
		t.Fatalf("dead letters = %v, want the malformed record", dead)
	}
}
