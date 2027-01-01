package order_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
)

type paysAfterRead struct {
	*fake.InMemoryOrderRepository
	t *testing.T
}

func (r paysAfterRead) GetOrder(ctx context.Context, id string) (store.Order, error) {
	o, err := r.InMemoryOrderRepository.GetOrder(ctx, id)
	if err == nil && o.Status == store.OrderStatusPending {
		if _, perr := r.UpdateOrderStatusFrom(ctx, id, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, ""); perr != nil {
			r.t.Fatal(perr)
		}
	}
	return o, err
}

func TestAPaymentBetweenTheReadAndTheHandOverIsNotShippedUnchecked(t *testing.T) {
	ctx := context.Background()
	repo := fake.NewInMemoryOrderRepository()
	if _, err := repo.CreateOrder(ctx, store.Order{
		Items: oneLine(1),
		ID:    "ord_race", BuyerID: "b", SellerID: "s", Status: store.OrderStatusPending, PaymentMethod: onlinePaymentMethod,
	}); err != nil {
		t.Fatal(err)
	}
	svc := newSvc(t, paysAfterRead{repo, t}, nil, nil, nil, nil, nil)

	_, err := svc.UpdateOrderStatus(ctx, "ord_race", order.ActorSeller, store.OrderStatusShipped)

	if !errors.Is(err, order.ErrInvalidStatus) {
		t.Fatalf("err = %v, want ErrInvalidStatus", err)
	}
	got, err := repo.GetOrder(ctx, "ord_race")
	if err != nil || got.Status != store.OrderStatusPaid || got.TrackingNumber != "" {
		t.Fatalf("order %v %+v, want paid and not handed over", err, got)
	}
}
