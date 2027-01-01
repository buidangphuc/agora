package store_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

func TestStatusChangeWritesItsFactsInOrder(t *testing.T) {
	pool := pgPool(t)
	var facts []string
	failOn := ""
	fact := func(name, id string) (outbox.Row, error) {
		facts = append(facts, name)
		if name == failOn {
			return outbox.Row{}, errors.New("no row")
		}
		return outbox.Row{EventID: uid("evt"), AggregateType: "Order", AggregateID: id, EventType: name, Payload: []byte("x")}, nil
	}
	orders := store.NewPostgresOrderRepository(pool, newOutbox(t, pool),
		store.WithPaidOutbox(func(o store.Order) (outbox.Row, error) { return fact("paid", o.ID) }),
		store.WithCancelledOutbox(func(o store.Order) (outbox.Row, error) { return fact("cancelled", o.ID) }),
		store.WithCompletedOutbox(func(o store.Order) (outbox.Row, error) {
			return fact(fmt.Sprintf("completed by %d", o.CompletedBy), o.ID)
		}),
		store.WithShippedOutbox(func(o store.Order, _ string) (outbox.Row, error) { return fact("shipped", o.ID) }),
		store.WithListingSalesOutbox(func(c store.ListingSalesChange) (outbox.Row, error) { return fact("sales", c.ListingID) }),
	)

	const online = 2
	type move struct {
		to    store.OrderStatus
		facts []string
	}
	cases := []struct {
		name   string
		method int32
		moves  []move
	}{
		{"online order completed", online, []move{
			{store.OrderStatusPaid, []string{"paid", "sales"}},
			{store.OrderStatusShipped, []string{"shipped"}},
			{store.OrderStatusCompleted, []string{"completed by 3"}},
		}},
		{"cash on delivery order completed", store.CodPaymentMethod, []move{
			{store.OrderStatusShipped, []string{"shipped"}},
			{store.OrderStatusCompleted, []string{"sales", "completed by 3"}},
		}},
		{"paid order cancelled", online, []move{
			{store.OrderStatusPaid, []string{"paid", "sales"}},
			{store.OrderStatusCancelled, []string{"cancelled", "sales"}},
		}},
		{"unpaid order cancelled", online, []move{
			{store.OrderStatusCancelled, []string{"cancelled"}},
		}},
	}
	refusal := map[string]string{
		"paid":           "build order paid outbox row: no row",
		"cancelled":      "build order cancelled outbox row: no row",
		"completed by 3": "build order completed outbox row: no row",
		"shipped":        "build order shipped outbox row: no row",
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o, err := orders.CreateOrder(t.Context(), store.Order{
				BuyerID: "b", SellerID: "s", TotalAmount: 10, Currency: "VND", PaymentMethod: tc.method,
				Items: []store.OrderItem{{ListingID: uid("lst"), Quantity: 1, UnitPrice: 10}},
			})
			if err != nil {
				t.Fatal(err)
			}
			from := store.OrderStatusPending
			for _, m := range tc.moves {
				code := ""
				if m.to == store.OrderStatusShipped {
					code = "TRK-" + o.ID
				}
				if m.to == store.OrderStatusCompleted {
					deliver(t, orders, o.ID)
				}
				step := func() (store.Order, error) {
					facts = nil
					return orders.UpdateOrderStatusFrom(t.Context(), o.ID, m.to, []store.OrderStatus{from}, code, store.WithCompletedBy(3))
				}
				for _, name := range m.facts {
					want, ok := refusal[name]
					if !ok {
						continue
					}
					failOn = name
					_, err := step()
					failOn = ""
					if err == nil || err.Error() != want {
						t.Fatalf("to %v with a failing %q fact: got %v, want %q", m.to, name, err, want)
					}
					if got, gerr := orders.GetOrder(t.Context(), o.ID); gerr != nil || got.Status != from {
						t.Fatalf("to %v with a failing %q fact: order is %v (%v), want %v", m.to, name, got.Status, gerr, from)
					}
				}
				got, err := step()
				if err != nil {
					t.Fatalf("to %v: %v", m.to, err)
				}
				if got.Status != m.to || !slices.Equal(facts, m.facts) {
					t.Fatalf("to %v: status %v, facts %q, want %q", m.to, got.Status, facts, m.facts)
				}
				from = m.to
			}
		})
	}
}
