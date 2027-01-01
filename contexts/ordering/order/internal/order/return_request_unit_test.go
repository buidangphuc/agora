package order_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
)

func TestReturnRequestIsAcceptedOnlyForTheBuyerInTime(t *testing.T) {
	end := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		status  store.OrderStatus
		window  *time.Time
		now     time.Time
		buyer   string
		orderID string
		reason  string
		want    error
	}{
		{name: "completed just before the window ends", status: store.OrderStatusCompleted, window: &end, now: end.Add(-1)},
		{name: "completed at the window end", status: store.OrderStatusCompleted, window: &end, now: end, want: order.ErrReturnWindowClosed},
		{name: "completed after the window end", status: store.OrderStatusCompleted, window: &end, now: end.Add(1), want: order.ErrReturnWindowClosed},
		{name: "completed without a window", status: store.OrderStatusCompleted, now: end},
		{name: "shipped after any window", status: store.OrderStatusShipped, window: &end, now: end.Add(time.Hour)},
		{name: "pending", status: store.OrderStatusPending, window: &end, now: end.Add(1), want: order.ErrOrderCannotBeReturned},
		{name: "paid", status: store.OrderStatusPaid, window: &end, now: end.Add(1), want: order.ErrOrderCannotBeReturned},
		{name: "cancelled", status: store.OrderStatusCancelled, window: &end, now: end.Add(1), want: order.ErrOrderCannotBeReturned},
		{name: "another buyer on a closed window", status: store.OrderStatusCompleted, window: &end, now: end, buyer: "buyer_2", want: order.ErrUnauthorizedReturn},
		{name: "empty reason", status: store.OrderStatusShipped, now: end, reason: "empty", want: order.ErrInvalidReturnReason},
		{name: "reason of spaces", status: store.OrderStatusShipped, now: end, reason: "   ", want: order.ErrInvalidReturnReason},
		{name: "reason of tabs and newlines", status: store.OrderStatusShipped, now: end, reason: "\t\n", want: order.ErrInvalidReturnReason},
		{name: "no order id", status: store.OrderStatusShipped, now: end, orderID: "none", want: store.ErrOrderNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, at := context.Background(), time.Now()
			orders, returns := fake.NewInMemoryOrderRepository(), fake.NewInMemoryReturnRepository()
			svc := newSvc(t, orders, nil, returns, nil, nil, nil, order.WithClock(func() time.Time { return tc.now }))
			if _, err := orders.CreateOrder(ctx, store.Order{
				Items: oneLine(5000),
				ID:    "o-1", BuyerID: "buyer_1", SellerID: "seller_1", Status: tc.status, TotalAmount: 5000, ReturnWindowEndsAt: tc.window, DeliveredAt: &at,
			}); err != nil {
				t.Fatal(err)
			}
			buyer, orderID, reason := "buyer_1", "o-1", "broken"
			if tc.buyer != "" {
				buyer = tc.buyer
			}
			if tc.orderID == "none" {
				orderID = ""
			}
			switch tc.reason {
			case "":
			case "empty":
				reason = ""
			default:
				reason = tc.reason
			}

			got, err := svc.CreateReturnRequest(ctx, buyer, orderID, reason, 0, 0)

			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			stored, lerr := returns.ListReturnsByOrder(ctx, "o-1")
			if lerr != nil {
				t.Fatal(lerr)
			}
			if tc.want != nil {
				if len(stored) != 0 {
					t.Fatalf("%d returns stored by a refused request, want none", len(stored))
				}
				return
			}
			if len(stored) != 1 || got.Status != store.ReturnStatusPending || got.SellerID != "seller_1" || got.RefundAmount != 5000 {
				t.Fatalf("stored %d, status %d, seller %q, refund %d; want one PENDING return of seller_1 for 5000",
					len(stored), got.Status, got.SellerID, got.RefundAmount)
			}
		})
	}
}
