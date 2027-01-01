// Package reconcile compares the stock reservations of orders with listing and
// finds the orders that hang on the road.
package reconcile

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	job "github.com/buidangphuc/agora/packages/go/pkg/reconcile"
)

const (
	RuleCancelledOrderStock = "cancelled_order_stock"
	RuleLiveOrderStock      = "live_order_stock"
	RuleUndeliveredOrder    = "undelivered_order"
	RuleReturnedStock       = "returned_stock"

	batch       = 200
	callTimeout = 10 * time.Second
)

// Rules are the rules of Stock.
var Rules = []string{RuleCancelledOrderStock, RuleLiveOrderStock, RuleReturnedStock, RuleUndeliveredOrder}

type Reservations interface {
	OrderReservationsUpdated(ctx context.Context, from, to time.Time, after store.OrderReservation, limit int) ([]store.OrderReservation, error)
	OrderReservationsByID(ctx context.Context, ids []string) ([]store.OrderReservation, error)
	UndeliveredOrders(ctx context.Context) ([]store.UndeliveredOrder, error)
}

type Listing interface {
	BatchGetReservations(ctx context.Context, req *listingv1.BatchGetReservationsRequest, opts ...grpc.CallOption) (*listingv1.BatchGetReservationsResponse, error)
}

func Stock(ours Reservations, listing Listing) job.Check {
	return func(ctx context.Context, p job.Period, open []job.Subject) ([]job.Difference, error) {
		var found []job.Difference
		compare := func(rows []store.OrderReservation) error {
			ds, err := compareStock(ctx, listing, rows)
			found = append(found, ds...)
			return err
		}
		var after store.OrderReservation
		for {
			rows, err := ours.OrderReservationsUpdated(ctx, p.From, p.To, after, batch)
			if err != nil {
				return nil, err
			}
			if err := compare(rows); err != nil {
				return nil, err
			}
			if len(rows) < batch {
				break
			}
			after = rows[len(rows)-1]
		}
		var ids []string
		for _, s := range open {
			if s.Rule != RuleUndeliveredOrder {
				ids = append(ids, s.ID[strings.LastIndex(s.ID, "/")+1:])
			}
		}
		for chunk := range slices.Chunk(ids, batch) {
			rows, err := ours.OrderReservationsByID(ctx, chunk)
			if err != nil {
				return nil, err
			}
			if err := compare(rows); err != nil {
				return nil, err
			}
		}
		hanging, err := ours.UndeliveredOrders(ctx)
		if err != nil {
			return nil, err
		}
		for _, o := range hanging {
			found = append(found, job.Difference{
				Subject: job.Subject{Rule: RuleUndeliveredOrder, ID: o.ID},
				Ours:    "order SHIPPED since " + o.ShippedAt.UTC().Format(time.DateOnly),
				Theirs:  "no delivery and no end of the parcel was heard",
			})
		}
		return found, nil
	}
}

func compareStock(ctx context.Context, listing Listing, rows []store.OrderReservation) ([]job.Difference, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	resp, err := listing.BatchGetReservations(ctx, &listingv1.BatchGetReservationsRequest{ReservationIds: ids})
	if err != nil {
		return nil, fmt.Errorf("read reservations of listing: %w", err)
	}
	theirs := make(map[string]*listingv1.ReservationState, len(rows))
	for _, s := range resp.GetReservations() {
		theirs[s.GetReservationId()] = s
	}
	var found []job.Difference
	for _, r := range rows {
		s := theirs[r.ID]
		if rule, ok := brokenRule(r, s); ok {
			ours := fmt.Sprintf("order %s, %d unit(s)", statusName(r.OrderStatus), r.Quantity)
			if r.Status == store.ReservationStatusWrittenOff {
				ours += ", written off"
			}
			found = append(found, difference(rule, r, ours, reservationText(s)))
		}
		if back := s.GetReturnedQuantity(); r.OrderStatus != store.OrderStatusCancelled && (back < r.Returned || back > r.Returned+r.Owed) {
			found = append(found, difference(RuleReturnedStock, r,
				fmt.Sprintf("%d unit(s) returned, %d owed", r.Returned, r.Owed),
				fmt.Sprintf("%s, %d came back", reservationText(s), back)))
		}
	}
	return found, nil
}

func difference(rule string, r store.OrderReservation, ours, theirs string) job.Difference {
	return job.Difference{Subject: job.Subject{Rule: rule, ID: r.OrderID + "/" + r.ID}, Ours: ours, Theirs: theirs}
}

func brokenRule(r store.OrderReservation, s *listingv1.ReservationState) (string, bool) {
	if r.OrderStatus == store.OrderStatusCancelled && r.Status != store.ReservationStatusWrittenOff {
		held := s != nil && s.GetStatus() != listingv1.ReservationStatus_RESERVATION_STATUS_RELEASED
		return RuleCancelledOrderStock, held
	}
	kept := s.GetStatus() == listingv1.ReservationStatus_RESERVATION_STATUS_COMMITTED && s.GetQuantity() == r.Quantity
	return RuleLiveOrderStock, !kept
}

func statusName(s store.OrderStatus) string {
	return strings.TrimPrefix(orderv1.OrderStatus(s).String(), "ORDER_STATUS_")
}

func reservationText(s *listingv1.ReservationState) string {
	if s == nil {
		return "no reservation"
	}
	return fmt.Sprintf("reservation %s, %d unit(s)", strings.TrimPrefix(s.GetStatus().String(), "RESERVATION_STATUS_"), s.GetQuantity())
}
