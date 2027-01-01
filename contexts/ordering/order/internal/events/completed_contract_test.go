package events_test

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheCompletedEventMatchesTheGoldenFileThatReferralReads(t *testing.T) {
	completedAt := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	windowEnd := completedAt.Add(15 * 24 * time.Hour)
	o := goldenOrder()
	o.CompletedAt, o.ReturnWindowEndsAt = &completedAt, &windowEnd
	o.CreatedAt = completedAt.Add(-5 * 24 * time.Hour)
	o.CompletedBy = int32(orderv1.CompletedBy_COMPLETED_BY_BUYER)
	o.FillPaid()
	row, err := events.BuildCompletedOutboxRow(o)
	if err != nil {
		t.Fatal(err)
	}
	testkit.MatchGoldenEvent(t, "testdata/order_completed.golden.json", row.Payload, &eventsv1.EventEnvelope{}, &orderv1.OrderCompleted{})
}

func completedEvent(t *testing.T, o store.Order) *orderv1.OrderCompleted {
	t.Helper()
	row, err := events.BuildCompletedOutboxRow(o)
	if err != nil {
		t.Fatal(err)
	}
	ev := &orderv1.OrderCompleted{}
	decodeEnvelope(t, row.Payload, ev)
	return ev
}

func cashSaleOrder(paidAt *time.Time) store.Order {
	o := completedOrder(orderv1.CompletedBy_COMPLETED_BY_BUYER, paidAt)
	o.TotalAmount, o.ShippingFee = 530000, 30000
	o.Items = []store.OrderItem{
		{ListingID: "listing-1", VariantID: "variant-1", Quantity: 2, UnitPrice: 200000},
		{ListingID: "listing-2", Quantity: 1, UnitPrice: 100000},
	}
	o.FillPaid()
	o.UndoneGoods = 200000
	return o
}

func TestACashCompletionCarriesItsSale(t *testing.T) {
	ev := completedEvent(t, cashSaleOrder(nil))
	want := []*orderv1.OrderLineItemFact{
		{ListingId: "listing-1", VariantId: "variant-1", SellerId: "seller-1", Quantity: 2, UnitPrice: 200000, Currency: "VND"},
		{ListingId: "listing-2", SellerId: "seller-1", Quantity: 1, UnitPrice: 100000, Currency: "VND"},
	}
	if len(ev.GetItems()) != len(want) {
		t.Fatalf("%d lines, want %d", len(ev.GetItems()), len(want))
	}
	for i, line := range want {
		if !proto.Equal(line, ev.GetItems()[i]) {
			t.Errorf("line %d = %v, want %v", i, ev.GetItems()[i], line)
		}
	}
	if ev.GetGoodsPaid() != 500000 || ev.GetGoodsUndone() != 200000 || ev.GetGoodsClosed() {
		t.Errorf("sums = %d paid, %d undone, closed %v", ev.GetGoodsPaid(), ev.GetGoodsUndone(), ev.GetGoodsClosed())
	}

	placedAt := time.Date(2026, 10, 15, 6, 0, 0, 0, time.UTC)
	placed := cashSaleOrder(nil)
	placed.CreatedAt = placedAt
	if got := completedEvent(t, placed).GetPlacedAt(); got == nil || !placedAt.Equal(got.AsTime()) {
		t.Errorf("placed_at = %v, want %v", got, placedAt)
	}

	closed := cashSaleOrder(nil)
	closed.GoodsClosed = true
	if !completedEvent(t, closed).GetGoodsClosed() {
		t.Error("the closed goods are not told")
	}
}

func TestAnOnlineCompletionCarriesNoLines(t *testing.T) {
	paidAt := time.Date(2026, 10, 10, 8, 0, 0, 0, time.UTC)
	o := cashSaleOrder(&paidAt)
	o.GoodsClosed = true
	o.CreatedAt = paidAt.Add(-time.Hour)
	ev := completedEvent(t, o)
	if len(ev.GetItems()) != 0 || ev.GetGoodsPaid() != 0 || ev.GetGoodsUndone() != 0 || ev.GetGoodsClosed() {
		t.Errorf("an online completion carries %d lines, %d paid, %d undone, closed %v",
			len(ev.GetItems()), ev.GetGoodsPaid(), ev.GetGoodsUndone(), ev.GetGoodsClosed())
	}
	if ev.GetPlacedAt() != nil {
		t.Errorf("an online completion carries placed_at %v", ev.GetPlacedAt())
	}
}

func TestOnlyAnUndoAfterTheCashCompletionCarriesTheTimeOfTheSale(t *testing.T) {
	paidAt := time.Date(2026, 10, 10, 8, 0, 0, 0, time.UTC)
	completedAt := *completedOrder(orderv1.CompletedBy_COMPLETED_BY_BUYER, nil).CompletedAt
	shipped := cashSaleOrder(nil)
	shipped.Status, shipped.CompletedAt = store.OrderStatusShipped, nil
	for name, c := range map[string]struct {
		order store.Order
		want  *time.Time
	}{
		"online":                 {cashSaleOrder(&paidAt), nil},
		"cash before completion": {shipped, nil},
		"cash after completion":  {cashSaleOrder(nil), &completedAt},
	} {
		t.Run(name, func(t *testing.T) {
			_, body, err := events.BuildUndoDecidedOutboxRow(store.DecidedUndo{
				Order: c.order, Undo: store.Undo{ID: "return:r-1", DecidedAt: completedAt.Add(24 * time.Hour)},
			})
			if err != nil {
				t.Fatal(err)
			}
			ev := &orderv1.UndoDecided{}
			if err := proto.Unmarshal(body, ev); err != nil {
				t.Fatal(err)
			}
			if c.want == nil && ev.CashSaleAt != nil || c.want != nil && !c.want.Equal(ev.GetCashSaleAt().AsTime()) {
				t.Errorf("cash_sale_at = %v, want %v", ev.GetCashSaleAt(), c.want)
			}
		})
	}
}
