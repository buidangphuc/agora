package events_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type (
	unusedAddress struct {
		identityv1.AddressServiceClient
	}
	unusedPromotion struct{ order.PromotionClient }
	idleFlash       struct{ order.OrderFlashClient }
	unusedXu        struct{ order.XuClient }
)

func (idleFlash) ReleaseFlashSaleStock(context.Context, *promotionv1.ReleaseFlashSaleStockRequest, ...grpc.CallOption) (*promotionv1.ReleaseFlashSaleStockResponse, error) {
	return &promotionv1.ReleaseFlashSaleStockResponse{}, nil
}

func (r *rig) parcelHandler() *events.ParcelHandler {
	r.t.Helper()
	r.orders = store.NewPostgresOrderRepository(r.pool, r.ob,
		store.WithCancelledOutbox(events.BuildCancelledOutboxRow),
		store.WithUndoOutbox(events.BuildUndoDecidedOutboxRow),
		store.WithClosedClaimOutbox(events.BuildReturnChangedOutboxRow))
	svc, err := order.NewOrderService(r.orders, store.NewPostgresCartRepository(r.pool), r.returns,
		store.NewPostgresShipmentRepository(r.pool, r.ob), upstreamtest.NewDomain(nil), unusedAddress{}, quietLogger(),
		order.WithSagaRepository(store.NewPostgresSagaRepository(r.pool)), order.WithOrderShipper(r.orders),
		order.WithPromotionClient(unusedPromotion{}), order.WithOrderFlashSaleClient(idleFlash{}), order.WithXuClient(unusedXu{}))
	if err != nil {
		r.t.Fatal(err)
	}
	return events.NewParcelHandler(r.orders, svc, r.pool, quietLogger())
}

func (r *rig) move(id string, from, to store.OrderStatus, code string, opts ...store.StatusOption) {
	r.t.Helper()
	if _, err := r.orders.UpdateOrderStatusFrom(r.t.Context(), id, to, []store.OrderStatus{from}, code, opts...); err != nil {
		r.t.Fatalf("move %s to %v: %v", id, to, err)
	}
}

func TestParcelStatesMoveARealOrder(t *testing.T) {
	const (
		pending, paid, shipped     = store.OrderStatusPending, store.OrderStatusPaid, store.OrderStatusShipped
		completed, cancelled       = store.OrderStatusCompleted, store.OrderStatusCancelled
		nothing, delivery, ending  = "nothing", "delivery", "ending"
		refusal                    = "refusal"
		returnedState              = logisticsv1.ParcelState_PARCEL_STATE_RETURNED
		deliveredState             = logisticsv1.ParcelState_PARCEL_STATE_DELIVERED
		returnedReason, staffCause = orderv1.CancelReason_CANCEL_REASON_PARCEL_RETURNED, orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL
	)
	reasons := map[logisticsv1.ParcelState]orderv1.CancelReason{
		returnedState: returnedReason,
		logisticsv1.ParcelState_PARCEL_STATE_CANCELLED: orderv1.CancelReason_CANCEL_REASON_PICKUP_FAILED,
		logisticsv1.ParcelState_PARCEL_STATE_LOST:      orderv1.CancelReason_CANCEL_REASON_PARCEL_LOST,
		logisticsv1.ParcelState_PARCEL_STATE_DAMAGED:   orderv1.CancelReason_CANCEL_REASON_PARCEL_DAMAGED,
	}
	r := newRig(t)
	h := r.parcelHandler()
	earlier := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	arrive := func(id string) {
		if marked, err := r.orders.MarkDelivered(t.Context(), id, parcelCode+id, earlier); err != nil || !marked {
			t.Fatalf("deliver %s: %v, %v", id, marked, err)
		}
	}
	handOver := func(id string) {
		r.move(id, pending, paid, "")
		r.move(id, paid, shipped, parcelCode+id)
	}
	cashHandOver := func(id string) { r.move(id, pending, shipped, parcelCode+id) }
	everyEnd := func(want string) map[logisticsv1.ParcelState]string {
		out := map[logisticsv1.ParcelState]string{}
		for state := range reasons {
			out[state] = want
		}
		return out
	}
	with := func(m map[logisticsv1.ParcelState]string, state logisticsv1.ParcelState, want string) map[logisticsv1.ParcelState]string {
		m[state] = want
		return m
	}
	for name, tc := range map[string]struct {
		prepare func(id string)
		want    map[logisticsv1.ParcelState]string
	}{
		"shipped":      {handOver, with(everyEnd(ending), deliveredState, delivery)},
		"shipped cash": {cashHandOver, with(everyEnd(ending), deliveredState, delivery)},
		"shipped delivered": {
			func(id string) { handOver(id); arrive(id) },
			with(everyEnd(refusal), deliveredState, nothing),
		},
		"completed delivered": {
			func(id string) { handOver(id); arrive(id); r.move(id, shipped, completed, "") },
			with(everyEnd(refusal), deliveredState, nothing),
		},
		"completed by an older version": {
			func(id string) {
				handOver(id)
				arrive(id)
				r.move(id, shipped, completed, "")
				if _, err := r.pool.Exec(t.Context(), `UPDATE orders SET delivered_at = NULL WHERE id = $1`, id); err != nil {
					t.Fatal(err)
				}
			},
			with(everyEnd(refusal), deliveredState, delivery),
		},
		"cancelled returned": {
			func(id string) {
				handOver(id)
				r.move(id, shipped, cancelled, "", store.WithCancelReason(int32(returnedReason)), store.WithParcelCode(parcelCode+id))
			},
			with(with(everyEnd(refusal), returnedState, nothing), deliveredState, refusal),
		},
		"pending": {func(string) {}, with(everyEnd(refusal), deliveredState, refusal)},
		"paid":    {func(id string) { r.move(id, pending, paid, "") }, with(everyEnd(refusal), deliveredState, refusal)},
		"cancelled by staff": {
			func(id string) {
				r.move(id, pending, paid, "")
				r.move(id, paid, cancelled, "", store.WithCancelReason(int32(staffCause)))
			},
			with(everyEnd(refusal), deliveredState, refusal),
		},
	} {
		for state, want := range tc.want {
			t.Run(name+"/"+state.String(), func(t *testing.T) {
				id := r.createOrder(store.Order{BuyerID: t.Name(), TotalAmount: 5000, Currency: "VND"}).ID
				tc.prepare(id)
				before := r.order(id)
				undos, cancels := r.outboxRowsOfType(id, events.UndoDecidedEventType), r.outboxRowsOfType(id, events.OrderCancelledEventType)
				m := moved(id, state)
				m.Code = parcelCode + id

				for _, eventID := range []string{"evt-1-" + id, "evt-1-" + id, "evt-2-" + id} {
					wantAck, wantMarked := acknowledged, 1
					if want == refusal {
						wantAck, wantMarked = parked, 0
					}
					if err := h.Handle(t.Context(), parcelRecord(t, eventID, m)); ackOf(err) != wantAck {
						t.Fatalf("%s was %s (%v), want %s", eventID, ackOf(err), err, wantAck)
					}
					if n := r.processedRows(parcelConsumer, eventID); n != wantMarked {
						t.Errorf("%s: processed_events rows = %d, want %d", eventID, n, wantMarked)
					}
				}

				got := r.order(id)
				wantStatus, wantReason, wantDelivered, wantRows := before.Status, before.CancelReason, before.DeliveredAt, 0
				switch want {
				case delivery:
					wantDelivered = &parcelAt
				case ending:
					wantStatus, wantReason, wantRows = cancelled, int32(reasons[state]), 1
				}
				if got.Status != wantStatus || got.CancelReason != wantReason {
					t.Errorf("order = status %v reason %d, want %v and %d", got.Status, got.CancelReason, wantStatus, wantReason)
				}
				if (got.DeliveredAt == nil) != (wantDelivered == nil) || got.DeliveredAt != nil && !got.DeliveredAt.Equal(*wantDelivered) {
					t.Errorf("delivered at %v, want %v", got.DeliveredAt, wantDelivered)
				}
				if n := r.outboxRowsOfType(id, events.UndoDecidedEventType) - undos; n != wantRows {
					t.Errorf("new UndoDecided rows = %d, want %d", n, wantRows)
				}
				if n := r.outboxRowsOfType(id, events.OrderCancelledEventType) - cancels; n != wantRows {
					t.Errorf("new OrderCancelled rows = %d, want %d", n, wantRows)
				}
			})
		}
	}
}
