package order

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

// ErrActorForbidden: the caller's class may never request this target status.
// -> PERMISSION_DENIED (checked before the order's status, so it reveals nothing).
var ErrActorForbidden = errors.New("caller may not request this order status")

// Actor is the class of caller asking for a status change.
type Actor int

const (
	// ActorNone is a caller who is neither the order's buyer, its seller nor an admin.
	ActorNone Actor = iota
	// ActorBuyer is the order's buyer (cancels through CancelOrder).
	ActorBuyer
	// ActorSeller is the order's seller, or an admin on UpdateOrderStatus.
	ActorSeller
	// ActorSystem is an internal caller: the PaymentSettled consumer.
	ActorSystem
	ActorDispute
	ActorEnforcement
	ActorDelivery
	ActorStaff
)

func (a Actor) String() string {
	switch a {
	case ActorBuyer:
		return "buyer"
	case ActorSeller:
		return "seller"
	case ActorSystem:
		return "system"
	case ActorDispute:
		return "dispute"
	case ActorEnforcement:
		return "enforcement"
	case ActorDelivery:
		return "delivery"
	case ActorStaff:
		return "staff"
	}
	return "none"
}

type transition struct {
	from, to store.OrderStatus
	actors   []Actor
}

// orderTransitions is THE order status table (spec order-lifecycle-guards).
// Completed and Cancelled are terminal: no row leaves them.
//
//	Pending -> Paid       system (payment settlement only)
//	Pending -> Shipped    seller (cash-on-delivery hand-over)
//	Paid    -> Shipped    seller
//	Shipped -> Completed  buyer (receipt), system
//	Shipped -> Cancelled  delivery (the parcel never arrives), staff (it hangs)
//	Pending, Paid -> Cancelled  buyer (CancelOrder), staff (ForceFailSaga)
//	Pending -> Cancelled        system (payment-window expiry)
//	Pending, Paid -> Cancelled  enforcement (the seller is banned)
var orderTransitions = []transition{
	{store.OrderStatusPending, store.OrderStatusPaid, []Actor{ActorSystem}},
	{store.OrderStatusPending, store.OrderStatusShipped, []Actor{ActorSeller}},
	{store.OrderStatusPaid, store.OrderStatusShipped, []Actor{ActorSeller}},
	{store.OrderStatusShipped, store.OrderStatusCompleted, []Actor{ActorBuyer, ActorSystem}},
	{store.OrderStatusPending, store.OrderStatusCancelled, []Actor{ActorBuyer, ActorEnforcement}},
	{store.OrderStatusPaid, store.OrderStatusCancelled, []Actor{ActorBuyer, ActorEnforcement}},
	{store.OrderStatusPending, store.OrderStatusCancelled, []Actor{ActorSystem}},
	{store.OrderStatusShipped, store.OrderStatusCancelled, []Actor{ActorDelivery, ActorStaff}},
	{store.OrderStatusPending, store.OrderStatusCancelled, []Actor{ActorStaff}},
	{store.OrderStatusPaid, store.OrderStatusCancelled, []Actor{ActorStaff}},
}

// AllowedFrom returns the statuses from which actor may move an order to `to`:
// the allowedFrom set of the compare-and-set write, so the database enforces the
// table. Empty means the actor may never request `to`.
func AllowedFrom(to store.OrderStatus, actor Actor) []store.OrderStatus {
	var out []store.OrderStatus
	for _, t := range orderTransitions {
		if t.to != to {
			continue
		}
		for _, a := range t.actors {
			if a == actor {
				out = append(out, t.from)
				break
			}
		}
	}
	return out
}

type returnTransition struct {
	from, to store.ReturnStatus
	actors   []Actor
}

var returnTransitions = []returnTransition{
	{store.ReturnStatusPending, store.ReturnStatusApproved, []Actor{ActorSeller, ActorSystem, ActorDispute}},
	{store.ReturnStatusPending, store.ReturnStatusRejected, []Actor{ActorSeller}},
	{store.ReturnStatusApproved, store.ReturnStatusRefundDecided, []Actor{ActorSeller, ActorDispute, ActorSystem}},
	{store.ReturnStatusApproved, store.ReturnStatusRejected, []Actor{ActorSeller}},
	{store.ReturnStatusPending, store.ReturnStatusRefundDecided, []Actor{ActorDispute}},
	{store.ReturnStatusRejected, store.ReturnStatusRefundDecided, []Actor{ActorDispute}},
}

var returnStatusNames = map[store.ReturnStatus]string{
	store.ReturnStatusPending:       "pending",
	store.ReturnStatusApproved:      "approved",
	store.ReturnStatusRejected:      "rejected",
	store.ReturnStatusRefundDecided: "refund decided",
	store.ReturnStatusClosed:        "closed",
}

func CheckReturnTransition(from, to store.ReturnStatus, actor Actor) error {
	var targets []string
	for _, t := range returnTransitions {
		if t.from != from || !slices.Contains(t.actors, actor) {
			continue
		}
		if t.to == to {
			return nil
		}
		targets = append(targets, returnStatusNames[t.to])
	}
	name, known := returnStatusNames[from]
	switch {
	case len(targets) > 0:
		return fmt.Errorf("%w: %s can only transition to %s", ErrInvalidReturnStatus, name, strings.Join(targets, " or "))
	case known:
		return fmt.Errorf("%w: return is already in terminal state %v", ErrInvalidReturnStatus, from)
	}
	return fmt.Errorf("%w: unknown return status %v", ErrInvalidReturnStatus, from)
}

// cancelFrom is where a cancel may start (Pending or Paid).
var cancelFrom = AllowedFrom(store.OrderStatusCancelled, ActorBuyer)

// systemCancelFrom is where the system may cancel (Pending only).
var systemCancelFrom = AllowedFrom(store.OrderStatusCancelled, ActorSystem)

var enforcementCancelFrom = AllowedFrom(store.OrderStatusCancelled, ActorEnforcement)

var deliveryCancelFrom = AllowedFrom(store.OrderStatusCancelled, ActorDelivery)

var staffCancelFrom = AllowedFrom(store.OrderStatusCancelled, ActorStaff)
