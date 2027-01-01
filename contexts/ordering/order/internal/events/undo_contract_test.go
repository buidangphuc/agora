package events_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheUndosMatchTheGoldenFilesThatReadersUse(t *testing.T) {
	paidAt := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	order := func(id string, paid bool, cancel orderv1.CancelReason) store.Order {
		o := goldenOrder()
		o.ID, o.CancelReason = id, int32(cancel)
		if paid {
			o.PaidAt = &paidAt
		}
		o.FillPaid()
		if err := o.SpreadGoods(); err != nil {
			t.Fatal(err)
		}
		return o
	}
	ret := func(id string, reason orderv1.ReturnReason) *store.OrderReturn {
		return &store.OrderReturn{ID: id, RefundAmount: 120000, GoodsAmount: 120000, ReasonCode: reason, StatusChangedAt: paidAt}
	}

	goodwill := func(id string) *store.Goodwill {
		return &store.Goodwill{RefundID: id, Goods: 20000, Note: "late"}
	}
	claim := func(id, refundID string) *store.OrderReturn {
		c := goodwill(refundID).Claim(order("order-6", false, 0))
		c.ID, c.StatusChangedAt = id, paidAt
		return &c
	}

	parcel := func(paid bool, reason orderv1.CancelReason) store.Order {
		o := order("order-1", paid, reason)
		if !paid {
			o.PaymentMethod = store.CodPaymentMethod
		}
		return o
	}
	delivery := func(bearer orderv1.UndoBearer) store.UndoAsk {
		return store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_DELIVERY, BorneBy: bearer}
	}

	for name, c := range map[string]struct {
		order store.Order
		ask   store.UndoAsk
	}{
		"undo_decided_cancel_provider": {
			order("order-1", true, orderv1.CancelReason_CANCEL_REASON_CHANGED_MIND),
			store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_BUYER},
		},
		"undo_decided_cancel_none": {
			order("order-2", false, orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED),
			store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SYSTEM},
		},
		"undo_decided_return_provider": {
			order("order-3", true, 0),
			store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: ret("return-1", orderv1.ReturnReason_RETURN_REASON_DEFECTIVE)},
		},
		"undo_decided_return_cash": {
			order("order-4", false, 0),
			store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: ret("return-2", orderv1.ReturnReason_RETURN_REASON_WRONG_ITEM)},
		},
		"undo_decided_goodwill_provider": {
			order("order-5", true, 0),
			store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_STAFF, Goodwill: goodwill("refund-1")},
		},
		"undo_decided_goodwill_cash": {
			order("order-6", false, 0),
			store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Goodwill: goodwill("refund-2"), Return: claim("return-3", "refund-2")},
		},
		"undo_decided_cancel_lost_provider": {
			parcel(true, orderv1.CancelReason_CANCEL_REASON_PARCEL_LOST), delivery(orderv1.UndoBearer_UNDO_BEARER_AGORA),
		},
		"undo_decided_cancel_lost_none": {
			parcel(false, orderv1.CancelReason_CANCEL_REASON_PARCEL_LOST), delivery(orderv1.UndoBearer_UNDO_BEARER_AGORA),
		},
		"undo_decided_cancel_returned_provider": {
			parcel(true, orderv1.CancelReason_CANCEL_REASON_PARCEL_RETURNED), delivery(orderv1.UndoBearer_UNDO_BEARER_UNSPECIFIED),
		},
	} {
		t.Run(name, func(t *testing.T) {
			if c.ask.Goodwill == nil && c.ask.Return != nil {
				c.ask.Award = &store.ClaimAward{Goods: c.ask.Return.GoodsAmount, Shipping: c.ask.Return.ShippingAmount}
			}
			d, err := store.PlanUndo(c.order, c.ask, store.Before{})
			if err != nil {
				t.Fatal(err)
			}
			d.Undo.Seq, d.Undo.DecidedAt = 1, paidAt.Add(72*time.Hour)
			if c.ask.Goodwill != nil && d.Undo.DisputeFrom != nil {
				from := d.Undo.DecidedAt.Add(store.ApprovedCashGrace)
				d.Undo.DisputeFrom = &from
			}
			row, _, err := events.BuildUndoDecidedOutboxRow(d)
			if err != nil {
				t.Fatal(err)
			}
			testkit.MatchGoldenEvent(t, "testdata/"+name+".golden.json", row.Payload, &eventsv1.EventEnvelope{}, &orderv1.UndoDecided{})
		})
	}
}
