package order_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

// Scenarios: Order receipt: A rejected return on a shipped order can escalate;
// A rejected return inside the window after completion can escalate;
// A rejected return cannot escalate after the window closes;
// A return that is not rejected cannot escalate;
// COD claims: A late rejection, a settlement outside and an approved cash return can be disputed
func TestCanEscalateTable(t *testing.T) {
	now := time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)
	end := now.Add(time.Hour)
	past := now.Add(-time.Hour)
	day := 24 * time.Hour
	const (
		approved  = store.ReturnStatusApproved
		rejected  = store.ReturnStatusRejected
		settled   = store.ReturnStatusSettledOutside
		shipped   = store.OrderStatusShipped
		completed = store.OrderStatusCompleted
	)
	aged := []struct {
		name string
		rs   store.ReturnStatus
		os   store.OrderStatus
		paid bool
		age  time.Duration
		want bool
	}{
		{"settled for 6 days", settled, completed, false, 6 * day, true},
		{"settled for a moment less than 7 days", settled, shipped, false, 7*day - time.Second, true},
		{"settled for 7 days", settled, shipped, false, 7 * day, false},
		{"settled for 8 days", settled, completed, false, 8 * day, false},
		{"approved cash return for 2 days", approved, completed, false, 2 * day, false},
		{"approved cash return for 3 days", approved, completed, false, 3 * day, true},
		{"approved cash return for 90 days", approved, completed, false, 90 * day, true},
		{"approved online return for 4 days", approved, completed, true, 4 * day, false},
		{"rejected for 6 days after the window", rejected, completed, false, 6 * day, true},
		{"rejected for 8 days after the window", rejected, completed, false, 8 * day, false},
		{"rejected on a cancelled order", rejected, store.OrderStatusCancelled, false, day, false},
		{"refunded for a day", store.ReturnStatusRefunded, completed, true, day, false},
		{"pending for 5 days", store.ReturnStatusPending, completed, false, 5 * day, false},
	}
	for _, c := range aged {
		t.Run(c.name, func(t *testing.T) {
			o := store.Order{Status: c.os, ReturnWindowEndsAt: &past}
			if c.paid {
				o.PaidAt = &past
			}
			if got := order.CanEscalate(store.OrderReturn{Status: c.rs, StatusChangedAt: now.Add(-c.age)}, o, now); got != c.want {
				t.Fatalf("CanEscalate = %v, want %v", got, c.want)
			}
		})
	}

	cases := []struct {
		name   string
		rs     store.ReturnStatus
		os     store.OrderStatus
		window *time.Time
		want   bool
	}{
		{"rejected on shipped", store.ReturnStatusRejected, store.OrderStatusShipped, nil, true},
		{"rejected completed inside window", store.ReturnStatusRejected, store.OrderStatusCompleted, &end, true},
		{"rejected completed after window", store.ReturnStatusRejected, store.OrderStatusCompleted, &past, false},
		{"rejected completed at exact window end", store.ReturnStatusRejected, store.OrderStatusCompleted, &now, false},
		{"rejected completed without window", store.ReturnStatusRejected, store.OrderStatusCompleted, nil, false},
		{"rejected on paid", store.ReturnStatusRejected, store.OrderStatusPaid, nil, false},
		{"rejected on cancelled", store.ReturnStatusRejected, store.OrderStatusCancelled, nil, false},
		{"pending on shipped", store.ReturnStatusPending, store.OrderStatusShipped, nil, false},
		{"refunded on shipped", store.ReturnStatusRefunded, store.OrderStatusShipped, nil, false},
		{"pending completed inside window", store.ReturnStatusPending, store.OrderStatusCompleted, &end, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := order.CanEscalate(store.OrderReturn{Status: c.rs, StatusChangedAt: now.Add(-8 * day)}, store.Order{Status: c.os, ReturnWindowEndsAt: c.window}, now)
			if got != c.want {
				t.Fatalf("CanEscalate=%v want %v", got, c.want)
			}
		})
	}
}
