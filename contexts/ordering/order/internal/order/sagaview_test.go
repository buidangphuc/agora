package order_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type recordedReservations struct {
	store.SagaRepository
	rows []store.Reservation
	err  error
}

func (r recordedReservations) ListReservationsByOrder(context.Context, string) ([]store.Reservation, error) {
	return r.rows, r.err
}

type wantStep struct {
	status orderv1.SagaStepStatus
	at     *time.Time
}

func requireStep(t *testing.T, name string, got order.SagaStepView, want wantStep) {
	t.Helper()
	if got.Status != want.status {
		t.Errorf("%s = %s, want %s", name, got.Status, want.status)
	}
	if (got.At == nil) != (want.at == nil) || (got.At != nil && !got.At.Equal(*want.at)) {
		t.Errorf("%s time = %v, want %v", name, got.At, want.at)
	}
}

func TestSagaViewShowsOnlyRecordedFacts(t *testing.T) {
	const cash, online = store.CodPaymentMethod, store.CodPaymentMethod + 1
	at := func(hour, minute int) *time.Time {
		v := time.Date(2026, 3, 1, hour, minute, 0, 0, time.UTC)
		return &v
	}
	held := func(status store.ReservationStatus, created, updated *time.Time) store.Reservation {
		return store.Reservation{Status: status, CreatedAt: *created, UpdatedAt: *updated}
	}
	committed := held(store.ReservationStatusCommitted, at(10, 0), at(10, 5))
	success, pending, skipped := orderv1.SagaStepStatus_SAGA_STEP_STATUS_SUCCESS, orderv1.SagaStepStatus_SAGA_STEP_STATUS_PENDING, orderv1.SagaStepStatus_SAGA_STEP_STATUS_SKIPPED
	for _, tc := range []struct {
		name                    string
		status                  store.OrderStatus
		method                  int32
		paidAt, deliveredAt     *time.Time
		detail                  orderv1.SagaStepDetail
		rows                    []store.Reservation
		reserved, payment, last wantStep
		compensated, releasing  bool
	}{
		{name: "cash order pending", status: store.OrderStatusPending, method: cash, rows: []store.Reservation{committed},
			reserved: wantStep{success, at(10, 0)}, payment: wantStep{pending, nil}, last: wantStep{pending, nil}},
		{name: "cash order on its way", status: store.OrderStatusShipped, method: cash, rows: []store.Reservation{committed},
			reserved: wantStep{success, at(10, 0)}, payment: wantStep{pending, nil}, last: wantStep{success, nil}},
		{name: "cash order completed", status: store.OrderStatusCompleted, method: cash, rows: []store.Reservation{committed},
			reserved: wantStep{success, at(10, 0)}, payment: wantStep{success, nil}, last: wantStep{success, nil}},
		{name: "online order shipped without a payment time", status: store.OrderStatusShipped, method: online, rows: []store.Reservation{committed},
			reserved: wantStep{success, at(10, 0)}, payment: wantStep{success, nil}, last: wantStep{success, nil}},
		{name: "no reservations", status: store.OrderStatusPaid, method: online, paidAt: at(10, 30),
			reserved: wantStep{success, nil}, payment: wantStep{success, at(10, 30)}, last: wantStep{success, nil}},
		{name: "earliest of several reservations", status: store.OrderStatusPending, method: online,
			rows: []store.Reservation{
				held(store.ReservationStatusCommitted, at(10, 2), at(10, 5)),
				held(store.ReservationStatusCommitted, at(10, 1), at(10, 5)),
				held(store.ReservationStatusCommitted, at(10, 3), at(10, 5)),
			},
			reserved: wantStep{success, at(10, 1)}, payment: wantStep{pending, nil}, last: wantStep{pending, nil}},
		{name: "cancelled without reservations", status: store.OrderStatusCancelled, method: online,
			reserved: wantStep{success, nil}, payment: wantStep{skipped, nil}, last: wantStep{skipped, nil}},
		{name: "paid, cancelled and released", status: store.OrderStatusCancelled, method: online, paidAt: at(10, 30),
			rows: []store.Reservation{
				held(store.ReservationStatusReleased, at(10, 0), at(11, 5)),
				held(store.ReservationStatusReleased, at(10, 1), at(11, 0)),
			},
			reserved: wantStep{success, at(10, 0)}, payment: wantStep{success, at(10, 30)},
			last: wantStep{orderv1.SagaStepStatus_SAGA_STEP_STATUS_COMPENSATED, at(11, 5)}, compensated: true},
		{name: "cancelled and partly released", status: store.OrderStatusCancelled, method: online,
			rows: []store.Reservation{
				held(store.ReservationStatusCommitted, at(10, 0), at(10, 5)),
				held(store.ReservationStatusReleased, at(10, 1), at(11, 0)),
			},
			reserved: wantStep{success, at(10, 0)}, payment: wantStep{skipped, nil}, last: wantStep{pending, nil}, releasing: true},
		{
			name: "lost parcel", status: store.OrderStatusCancelled, method: online, paidAt: at(10, 30),
			rows: []store.Reservation{
				held(store.ReservationStatusWrittenOff, at(10, 0), at(11, 5)),
				held(store.ReservationStatusReleased, at(10, 1), at(11, 0)),
			},
			reserved: wantStep{success, at(10, 0)}, payment: wantStep{success, at(10, 30)},
			last: wantStep{orderv1.SagaStepStatus_SAGA_STEP_STATUS_COMPENSATED, at(11, 5)}, compensated: true,
			detail: orderv1.SagaStepDetail_SAGA_STEP_DETAIL_GOODS_WRITTEN_OFF,
		},
		{
			name: "cash order delivered", status: store.OrderStatusShipped, method: cash, deliveredAt: at(12, 0), rows: []store.Reservation{committed},
			reserved: wantStep{success, at(10, 0)}, payment: wantStep{success, nil}, last: wantStep{success, nil},
			detail: orderv1.SagaStepDetail_SAGA_STEP_DETAIL_CASH_ON_DELIVERY_COLLECTED,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := newSvc(t, nil, nil, nil, nil, nil, nil, order.WithSagaRepository(recordedReservations{rows: tc.rows}))

			view, err := svc.SagaView(context.Background(), store.Order{
				ID: "ord_1", Status: tc.status, PaymentMethod: tc.method, PaidAt: tc.paidAt, DeliveredAt: tc.deliveredAt, CreatedAt: *at(9, 0),
			})

			if err != nil {
				t.Fatal(err)
			}
			if len(view.Steps) != 4 {
				t.Fatalf("steps = %+v, want 4", view.Steps)
			}
			requireStep(t, "created", view.Steps[0], wantStep{success, at(9, 0)})
			last := orderv1.SagaStepKind_SAGA_STEP_KIND_CONFIRMATION
			if tc.status == store.OrderStatusCancelled {
				last = orderv1.SagaStepKind_SAGA_STEP_KIND_COMPENSATION
			}
			kinds := []orderv1.SagaStepKind{view.Steps[0].Kind, view.Steps[1].Kind, view.Steps[2].Kind, view.Steps[3].Kind}
			wantKinds := []orderv1.SagaStepKind{orderv1.SagaStepKind_SAGA_STEP_KIND_ORDER_CREATED, orderv1.SagaStepKind_SAGA_STEP_KIND_STOCK_RESERVED, orderv1.SagaStepKind_SAGA_STEP_KIND_PAYMENT, last}
			if !slices.Equal(kinds, wantKinds) {
				t.Errorf("steps = %v, want %v", kinds, wantKinds)
			}
			requireStep(t, "reserved", view.Steps[1], tc.reserved)
			requireStep(t, "payment", view.Steps[2], tc.payment)
			requireStep(t, "last step", view.Steps[3], tc.last)
			if tc.detail != orderv1.SagaStepDetail_SAGA_STEP_DETAIL_UNSPECIFIED {
				step := view.Steps[3]
				if tc.deliveredAt != nil {
					step = view.Steps[2]
				}
				if step.Detail != tc.detail {
					t.Errorf("detail = %v, want %v", step.Detail, tc.detail)
				}
			}
			if view.IsCompensated != tc.compensated || view.ReleasePending != tc.releasing {
				t.Errorf("compensated %v, release pending %v; want %v and %v", view.IsCompensated, view.ReleasePending, tc.compensated, tc.releasing)
			}
		})
	}
}

func TestSagaViewFailsWhenReservationsCannotBeRead(t *testing.T) {
	svc := newSvc(t, nil, nil, nil, nil, nil, nil, order.WithSagaRepository(recordedReservations{err: errStoreDown}))
	if view, err := svc.SagaView(context.Background(), store.Order{ID: "ord_1"}); !errors.Is(err, errStoreDown) || view.Steps != nil {
		t.Fatalf("view = %+v, %v; want the store error", view, err)
	}
}
