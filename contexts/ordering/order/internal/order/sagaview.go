package order

import (
	"context"
	"fmt"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// SagaStepView is one step; At is nil when the time was not recorded (a time is
// never invented).
type SagaStepView struct {
	Kind   orderv1.SagaStepKind
	Status orderv1.SagaStepStatus
	Detail orderv1.SagaStepDetail
	At     *time.Time
}

// SagaView is what GetSagaState reports, built only from persisted facts: the
// order row, its reservations and orders.paid_at.
type SagaView struct {
	Steps         []SagaStepView
	IsCompensated bool
	// ReleasePending: the order is Cancelled and a reservation is not released yet.
	ReleasePending bool
}

const paymentMethodCOD = 1

// SagaView derives an order's saga view (spec order-read-access):
//
//	Order created   SUCCESS, orders.created_at
//	Stock reserved  SUCCESS, time of the earliest reservation (none recorded: no time)
//	Payment         Pending -> PENDING; paid_at set -> SUCCESS at paid_at;
//	                Cancelled without paid_at -> SKIPPED; a cash-on-delivery order
//	                shipped and not delivered -> PENDING (collected on delivery);
//	                otherwise (paid before paid_at was recorded, COD delivered or
//	                completed) -> SUCCESS without a time
//	Confirmation    (not cancelled) Pending -> PENDING, otherwise SUCCESS
//	Compensation    (cancelled) every reservation RELEASED or WRITTEN_OFF ->
//	                COMPENSATED and is_compensated; any still held -> PENDING; none
//	                recorded -> SKIPPED
func (s *OrderService) SagaView(ctx context.Context, order store.Order) (SagaView, error) {
	reservations, err := s.sagaRepo.ListReservationsByOrder(ctx, order.ID)
	if err != nil {
		return SagaView{}, fmt.Errorf("load reservations of order %s: %w", order.ID, err)
	}

	created := order.CreatedAt
	view := SagaView{Steps: []SagaStepView{{
		Kind: orderv1.SagaStepKind_SAGA_STEP_KIND_ORDER_CREATED, Status: orderv1.SagaStepStatus_SAGA_STEP_STATUS_SUCCESS, At: &created,
		Detail: orderv1.SagaStepDetail_SAGA_STEP_DETAIL_ORDER_RECORDED,
	}}}

	reserved := SagaStepView{Kind: orderv1.SagaStepKind_SAGA_STEP_KIND_STOCK_RESERVED, Status: orderv1.SagaStepStatus_SAGA_STEP_STATUS_SUCCESS}
	if len(reservations) == 0 {
		reserved.Detail = orderv1.SagaStepDetail_SAGA_STEP_DETAIL_NO_RESERVATION_RECORD
	} else {
		first := reservations[0].CreatedAt
		for _, r := range reservations {
			if r.CreatedAt.Before(first) {
				first = r.CreatedAt
			}
		}
		reserved.At = &first
		reserved.Detail = orderv1.SagaStepDetail_SAGA_STEP_DETAIL_STOCK_HELD
	}
	view.Steps = append(view.Steps, reserved)

	cancelled := order.Status == store.OrderStatusCancelled
	payment := SagaStepView{Kind: orderv1.SagaStepKind_SAGA_STEP_KIND_PAYMENT}
	switch {
	case order.PaidAt != nil:
		paidAt := *order.PaidAt
		payment.Status, payment.At, payment.Detail = orderv1.SagaStepStatus_SAGA_STEP_STATUS_SUCCESS, &paidAt, orderv1.SagaStepDetail_SAGA_STEP_DETAIL_PAYMENT_CONFIRMED
	case order.Status == store.OrderStatusPending:
		payment.Status, payment.Detail = orderv1.SagaStepStatus_SAGA_STEP_STATUS_PENDING, orderv1.SagaStepDetail_SAGA_STEP_DETAIL_PAYMENT_AWAITED
	case cancelled:
		payment.Status, payment.Detail = orderv1.SagaStepStatus_SAGA_STEP_STATUS_SKIPPED, orderv1.SagaStepDetail_SAGA_STEP_DETAIL_CANCELLED_BEFORE_PAYMENT
	case order.Status == store.OrderStatusShipped && order.PaymentMethod == paymentMethodCOD && order.DeliveredAt == nil:
		payment.Status, payment.Detail = orderv1.SagaStepStatus_SAGA_STEP_STATUS_PENDING, orderv1.SagaStepDetail_SAGA_STEP_DETAIL_CASH_ON_DELIVERY_DUE
	case order.PaymentMethod == paymentMethodCOD && order.DeliveredAt != nil:
		payment.Status, payment.Detail = orderv1.SagaStepStatus_SAGA_STEP_STATUS_SUCCESS, orderv1.SagaStepDetail_SAGA_STEP_DETAIL_CASH_ON_DELIVERY_COLLECTED
	default:
		payment.Status, payment.Detail = orderv1.SagaStepStatus_SAGA_STEP_STATUS_SUCCESS, orderv1.SagaStepDetail_SAGA_STEP_DETAIL_PAID_TIME_NOT_RECORDED
	}
	view.Steps = append(view.Steps, payment)

	if !cancelled {
		confirmation := SagaStepView{Kind: orderv1.SagaStepKind_SAGA_STEP_KIND_CONFIRMATION, Status: orderv1.SagaStepStatus_SAGA_STEP_STATUS_SUCCESS, Detail: orderv1.SagaStepDetail_SAGA_STEP_DETAIL_ORDER_CONFIRMED}
		if order.Status == store.OrderStatusPending {
			confirmation.Status, confirmation.Detail = orderv1.SagaStepStatus_SAGA_STEP_STATUS_PENDING, orderv1.SagaStepDetail_SAGA_STEP_DETAIL_CONFIRMATION_AWAITED
		}
		view.Steps = append(view.Steps, confirmation)
		return view, nil
	}

	compensation := SagaStepView{Kind: orderv1.SagaStepKind_SAGA_STEP_KIND_COMPENSATION}
	if len(reservations) == 0 {
		compensation.Status = orderv1.SagaStepStatus_SAGA_STEP_STATUS_SKIPPED
		compensation.Detail = orderv1.SagaStepDetail_SAGA_STEP_DETAIL_NO_STOCK_TO_GIVE_BACK
		view.Steps = append(view.Steps, compensation)
		return view, nil
	}
	var lastRelease time.Time
	allEnded, writtenOff := true, false
	for _, r := range reservations {
		writtenOff = writtenOff || r.Status == store.ReservationStatusWrittenOff
		if r.Status != store.ReservationStatusReleased && r.Status != store.ReservationStatusWrittenOff {
			allEnded = false
			continue
		}
		if r.UpdatedAt.After(lastRelease) {
			lastRelease = r.UpdatedAt
		}
	}
	if allEnded {
		compensation.Status = orderv1.SagaStepStatus_SAGA_STEP_STATUS_COMPENSATED
		compensation.Detail = orderv1.SagaStepDetail_SAGA_STEP_DETAIL_STOCK_GIVEN_BACK
		if writtenOff {
			compensation.Detail = orderv1.SagaStepDetail_SAGA_STEP_DETAIL_GOODS_WRITTEN_OFF
		}
		compensation.At = &lastRelease
		view.IsCompensated = true
	} else {
		compensation.Status = orderv1.SagaStepStatus_SAGA_STEP_STATUS_PENDING
		compensation.Detail = orderv1.SagaStepDetail_SAGA_STEP_DETAIL_STOCK_RELEASE_PENDING
		view.ReleasePending = true
	}
	view.Steps = append(view.Steps, compensation)
	return view, nil
}
