package order_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/team-order/internal/order"
	"github.com/buidangphuc/team-order/internal/store"
	"github.com/buidangphuc/team-order/internal/store/fake"
)

func TestUpdateReturnStatusEveryPair(t *testing.T) {
	const (
		fromPending  = "invalid return status transition: pending can only transition to approved or rejected"
		fromApproved = "invalid return status transition: approved can only transition to refunded or rejected"
		fromRejected = "invalid return status transition: return is already in terminal state 3"
		fromRefunded = "invalid return status transition: return is already in terminal state 4"
		fromUnknown  = "invalid return status transition: unknown return status 9"
	)
	const unknown = store.ReturnStatus(9)
	targets := []store.ReturnStatus{
		store.ReturnStatusUnspecified, store.ReturnStatusPending, store.ReturnStatusApproved,
		store.ReturnStatusRejected, store.ReturnStatusRefunded, unknown,
	}
	refusals := map[store.ReturnStatus]string{
		store.ReturnStatusPending:  fromPending,
		store.ReturnStatusApproved: fromApproved,
		store.ReturnStatusRejected: fromRejected,
		store.ReturnStatusRefunded: fromRefunded,
		unknown:                    fromUnknown,
	}
	allowed := map[[2]store.ReturnStatus]bool{
		{store.ReturnStatusPending, store.ReturnStatusApproved}:  true,
		{store.ReturnStatusPending, store.ReturnStatusRejected}:  true,
		{store.ReturnStatusApproved, store.ReturnStatusRefunded}: true,
		{store.ReturnStatusApproved, store.ReturnStatusRejected}: true,
	}
	ctx := context.Background()
	paid := time.Now()
	for from, refusal := range refusals {
		for _, to := range targets {
			orders := fake.NewInMemoryOrderRepository()
			if _, err := orders.CreateOrder(ctx, store.Order{ID: "o", BuyerID: "b", SellerID: "s", PaidAt: &paid}); err != nil {
				t.Fatal(err)
			}
			returns := fake.NewInMemoryReturnRepository()
			ret, err := returns.CreateReturn(ctx, store.OrderReturn{OrderID: "o", BuyerID: "b", SellerID: "s", Status: from})
			if err != nil {
				t.Fatal(err)
			}
			_, err = newSvc(t, orders, nil, returns, nil, nil, nil, nil).UpdateReturnStatus(ctx, ret.ID, to)
			want := from
			if allowed[[2]store.ReturnStatus{from, to}] {
				want = to
				if err != nil {
					t.Errorf("%v -> %v: want success, got %v", from, to, err)
				}
			} else if !errors.Is(err, order.ErrInvalidReturnStatus) || err.Error() != refusal {
				t.Errorf("%v -> %v: got %v, want %q", from, to, err, refusal)
			}
			got, err := returns.GetReturn(ctx, ret.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != want {
				t.Errorf("%v -> %v: return is %v, want %v", from, to, got.Status, want)
			}
		}
	}
}
