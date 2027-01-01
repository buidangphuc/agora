package order_test

import (
	"testing"
	"time"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"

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
		rejected  = store.ReturnStatusRejected
		decided   = store.ReturnStatusRefundDecided
		shipped   = store.OrderStatusShipped
		completed = store.OrderStatusCompleted
		owes      = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES
		says      = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID
	)
	cashUndo := func(state orderv1.UndoMoneyState, since time.Duration) *store.Undo {
		from := now.Add(-since).Add(store.ApprovedCashGrace)
		return &store.Undo{MoneyState: state, MoneyStateAt: now.Add(-since), DisputeFrom: &from}
	}
	aged := []struct {
		name string
		rs   store.ReturnStatus
		os   store.OrderStatus
		undo *store.Undo
		age  time.Duration
		want bool
	}{
		{"reported for 6 days", decided, completed, cashUndo(says, 6*day), 0, true},
		{"reported for a moment less than 7 days", decided, shipped, cashUndo(says, 7*day-time.Second), 0, true},
		{"reported for 7 days", decided, shipped, cashUndo(says, 7*day), 0, false},
		{"reported for 8 days", decided, completed, cashUndo(says, 8*day), 0, false},
		{"cash owed for 2 days after the approval", decided, completed, cashUndo(owes, 2*day), 0, false},
		{"cash owed for 3 days after the approval", decided, completed, cashUndo(owes, 3*day), 0, true},
		{"cash owed for 90 days", decided, completed, cashUndo(owes, 90*day), 0, true},
		{"cash done", decided, completed, cashUndo(orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE, 4*day), 0, false},
		{"cash owed by ruling", decided, completed, cashUndo(orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED, 4*day), 0, false},
		{"approved and not decided", store.ReturnStatusApproved, completed, nil, 4 * day, false},
		{"rejected for 6 days after the window", rejected, completed, nil, 6 * day, true},
		{"rejected for 8 days after the window", rejected, completed, nil, 8 * day, false},
		{"rejected on a cancelled order", rejected, store.OrderStatusCancelled, nil, day, false},
		{"refunded online for a day", decided, completed, &store.Undo{MoneyState: orderv1.UndoMoneyState_UNDO_MONEY_STATE_TO_SEND}, day, false},
		{"pending for 5 days", store.ReturnStatusPending, completed, nil, 5 * day, false},
	}
	held := []struct {
		name  string
		age   time.Duration
		holds store.Holds
		again *time.Time
		want  bool
	}{
		{"rejected and held by a confirmed dispute", day, store.Holds{{ConfirmedAt: &past}}, nil, false},
		{"rejected long ago and held by an unconfirmed dispute", 30 * day, store.Holds{{}}, nil, true},
		{"rejected and disputed once", day, store.Holds{{ClosedAt: &past, End: store.HoldRuledForSeller}}, nil, false},
		{"rejected long ago with time given back", 30 * day, store.Holds{{ClosedAt: &past, End: store.HoldClosedByStaff, Until: &end}}, nil, true},
		{"rejected long ago with more days after the own claim", 30 * day, nil, &end, true},
		{"rejected long ago after the more days", 30 * day, nil, &past, false},
	}
	for _, c := range held {
		t.Run(c.name, func(t *testing.T) {
			ret := store.OrderReturn{Status: rejected, StatusChangedAt: now.Add(-c.age), Holds: c.holds, DisputeAgainUntil: c.again}
			if got := order.CanEscalate(ret, store.Order{Status: completed, ReturnWindowEndsAt: &past}, now); got != c.want {
				t.Fatalf("CanEscalate = %v, want %v", got, c.want)
			}
		})
	}
	for _, c := range aged {
		t.Run(c.name, func(t *testing.T) {
			o := store.Order{Status: c.os, ReturnWindowEndsAt: &past}
			if got := order.CanEscalate(store.OrderReturn{Status: c.rs, Undo: c.undo, StatusChangedAt: now.Add(-c.age)}, o, now); got != c.want {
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
		{"refunded on shipped", store.ReturnStatusRefundDecided, store.OrderStatusShipped, nil, false},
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
