package consumer_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
)

func TestAFirstOrderBoughtWithXuHoldsTheReward(t *testing.T) {
	for name, tc := range map[string]struct {
		money  int64
		status string
	}{
		"xu only": {0, store.RewardHeld},
		"money":   {500000, store.RewardReleased},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			invitedPair(t, e)
			err := e.order(context.Background(), consume.Record{Topic: "order.events", Key: []byte("o1"),
				Value: envelope(t, "oc-o1", typeOrderCompleted, &orderv1.OrderCompleted{
					OrderId: "o1", BuyerId: "bob", SellerId: "seller", TotalAmount: tc.money, Currency: "VND",
					CompletedAt: timestamppb.New(t0), ReturnWindowEndsAt: timestamppb.New(windowEnd),
				})})
			if err != nil {
				t.Fatal(err)
			}
			e.mustClose(t, "o1", false)
			if _, err := e.repo.ReleaseDue(context.Background(), store.ReleaseInput{At: windowEnd.Add(time.Hour), DailyCap: 5, LifetimeCap: 50, Location: time.UTC}); err != nil {
				t.Fatal(err)
			}
			rw, err := e.repo.GetRewardByOrder(context.Background(), "o1")
			if err != nil || rw.Status != tc.status {
				t.Errorf("reward %+v, %v, want %s", rw, err, tc.status)
			}
		})
	}
}
