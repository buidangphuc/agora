package consumer_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func completedOrder(mutate func(*orderv1.OrderCompleted)) *orderv1.OrderCompleted {
	ev := &orderv1.OrderCompleted{
		OrderId: "o-new", BuyerId: "invitee", SellerId: "seller", TotalAmount: 500000, Currency: "VND",
		CompletedAt: timestamppb.New(t0), ReturnWindowEndsAt: timestamppb.New(t0.Add(48 * time.Hour)),
	}
	if mutate != nil {
		mutate(ev)
	}
	return ev
}

func TestEventWithoutRequiredFieldIsPermanentAndWritesNothing(t *testing.T) {
	garbage := []byte{0xff, 0xff, 0xff, 0x01}
	for name, tc := range map[string]struct {
		typ     string
		eventID string
		payload proto.Message
		raw     []byte
	}{
		"completed without order_id":      {typ: typeOrderCompleted, eventID: "bad", payload: completedOrder(func(ev *orderv1.OrderCompleted) { ev.OrderId = "" })},
		"completed without buyer_id":      {typ: typeOrderCompleted, eventID: "bad", payload: completedOrder(func(ev *orderv1.OrderCompleted) { ev.BuyerId = "" })},
		"completed without return window": {typ: typeOrderCompleted, eventID: "bad", payload: completedOrder(func(ev *orderv1.OrderCompleted) { ev.ReturnWindowEndsAt = nil })},
		"completed with invalid return window": {typ: typeOrderCompleted, eventID: "bad", payload: completedOrder(func(ev *orderv1.OrderCompleted) {
			ev.ReturnWindowEndsAt = &timestamppb.Timestamp{Seconds: t0.Unix(), Nanos: -1}
		})},
		"completed with garbage payload": {typ: typeOrderCompleted, eventID: "bad", raw: garbage},
		"completed without event_id":     {typ: typeOrderCompleted, payload: completedOrder(nil)},
		"closed without order_id":        {typ: typeReturnsClosed, eventID: "bad", payload: &orderv1.OrderReturnsClosed{ClosedAt: timestamppb.New(t0)}},
		"closed without closed_at":       {typ: typeReturnsClosed, eventID: "bad", payload: &orderv1.OrderReturnsClosed{OrderId: "o-pending"}},
		"closed without event_id":        {typ: typeReturnsClosed, payload: &orderv1.OrderReturnsClosed{OrderId: "o-pending", ClosedAt: timestamppb.New(t0)}},
		"registered without user_id":     {typ: typeUserRegistered, eventID: "bad", payload: &identityv1.UserRegistered{ReferralCode: "CODE-INVITER"}},
		"registered without event_id":    {typ: typeUserRegistered, payload: &identityv1.UserRegistered{UserId: "newcomer", ReferralCode: "CODE-INVITER"}},
		"erased without event_id":        {typ: typeUserErased, payload: &identityv1.UserErased{UserId: "inviter"}},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			ctx := context.Background()
			code := e.seedUser(t, "inviter")
			e.mustRegister(t, "earlier", code)
			e.mustComplete(t, "o-pending", "earlier", t0.Add(48*time.Hour))
			e.mustRegister(t, "invitee", code)
			rows := len(e.rows())

			value := rawEnvelope(t, tc.eventID, tc.typ, tc.raw)
			if tc.payload != nil {
				value = envelope(t, tc.eventID, tc.typ, tc.payload)
			}
			handler := map[string]consume.Handler{
				typeOrderCompleted: e.order, typeReturnsClosed: e.order, typeUserRegistered: e.identity, typeUserErased: e.erasure(),
			}[tc.typ]
			if err := handler(ctx, consume.Record{Topic: "events", Key: []byte("k"), Value: value}); err == nil || !isPermanent(err) {
				t.Errorf("err = %v, want a permanent error", err)
			}

			if totals, _ := e.repo.RewardTotals(ctx, "inviter"); totals != (store.RewardTotals{PendingXU: 10000}) {
				t.Errorf("reward totals = %+v, want only the earlier pending reward", totals)
			}
			for _, buyer := range []string{"", "invitee"} {
				if ordered, _ := e.repo.HasCompletedOrder(ctx, buyer); ordered {
					t.Errorf("a first order was stored for buyer %q", buyer)
				}
			}
			for _, user := range []string{"", "newcomer"} {
				if _, err := e.repo.RegisteredAt(ctx, user); err == nil {
					t.Errorf("a registration was stored for user %q", user)
				}
			}
			if c, a, o := e.hasIdentity("inviter"); !c || !a || !o {
				t.Errorf("inviter rows changed: code=%v account=%v first-order=%v", c, a, o)
			}
			if n := len(e.rows()); n != rows {
				t.Errorf("outbox grew from %d to %d rows", rows, n)
			}
		})
	}
}
