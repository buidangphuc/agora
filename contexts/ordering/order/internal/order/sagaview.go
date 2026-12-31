package order

import (
	"context"
	"fmt"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// CompensationReasonCancelled is the neutral compensation reason of a cancelled
// order (the view does not guess why it was cancelled).
const CompensationReasonCancelled = "order cancelled"

// SagaStepView is one step; At is nil when the time was not recorded (a time is
// never invented).
type SagaStepView struct {
	Kind   orderv1.SagaStepKind
	Status orderv1.SagaStepStatus
	Detail string
	At     *time.Time
}

// SagaView is what GetSagaState reports, built only from persisted facts: the
// order row, its reservations and orders.paid_at.
type SagaView struct {
	CurrentStep        string
	Steps              []SagaStepView
	IsCompensated      bool
	CompensationReason string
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
		Detail: "Đơn hàng được ghi trên Order DB",
	}}}

	reserved := SagaStepView{Kind: orderv1.SagaStepKind_SAGA_STEP_KIND_STOCK_RESERVED, Status: orderv1.SagaStepStatus_SAGA_STEP_STATUS_SUCCESS}
	if len(reservations) == 0 {
		reserved.Detail = "Không có bản ghi giữ tồn kho (đơn có từ trước khi theo dõi saga)"
	} else {
		first := reservations[0].CreatedAt
		for _, r := range reservations {
			if r.CreatedAt.Before(first) {
				first = r.CreatedAt
			}
		}
		reserved.At = &first
		reserved.Detail = "Đã giữ tồn kho ở listing"
	}
	view.Steps = append(view.Steps, reserved)

	cancelled := order.Status == store.OrderStatusCancelled
	payment := SagaStepView{Kind: orderv1.SagaStepKind_SAGA_STEP_KIND_PAYMENT}
	switch {
	case order.PaidAt != nil:
		paidAt := *order.PaidAt
		payment.Status, payment.At, payment.Detail = orderv1.SagaStepStatus_SAGA_STEP_STATUS_SUCCESS, &paidAt, "Thanh toán đã được xác nhận"
	case order.Status == store.OrderStatusPending:
		payment.Status, payment.Detail = orderv1.SagaStepStatus_SAGA_STEP_STATUS_PENDING, "Đang chờ thanh toán"
	case cancelled:
		payment.Status, payment.Detail = orderv1.SagaStepStatus_SAGA_STEP_STATUS_SKIPPED, "Đơn bị hủy trước khi có thanh toán"
	case order.Status == store.OrderStatusShipped && order.PaymentMethod == paymentMethodCOD && order.DeliveredAt == nil:
		payment.Status, payment.Detail = orderv1.SagaStepStatus_SAGA_STEP_STATUS_PENDING, "Thu tiền khi giao hàng (COD)"
	case order.PaymentMethod == paymentMethodCOD && order.DeliveredAt != nil:
		payment.Status, payment.Detail = orderv1.SagaStepStatus_SAGA_STEP_STATUS_SUCCESS, "Đã thu tiền khi giao hàng (COD)"
	default:
		payment.Status, payment.Detail = orderv1.SagaStepStatus_SAGA_STEP_STATUS_SUCCESS, "Thanh toán đã hoàn tất (không ghi nhận thời điểm)"
	}
	view.Steps = append(view.Steps, payment)

	if !cancelled {
		confirmation := SagaStepView{Kind: orderv1.SagaStepKind_SAGA_STEP_KIND_CONFIRMATION, Status: orderv1.SagaStepStatus_SAGA_STEP_STATUS_SUCCESS, Detail: "Đơn hàng đã được xác nhận"}
		if order.Status == store.OrderStatusPending {
			confirmation.Status, confirmation.Detail = orderv1.SagaStepStatus_SAGA_STEP_STATUS_PENDING, "Chờ xác nhận"
		}
		view.Steps = append(view.Steps, confirmation)
		view.CurrentStep = currentStepFor(order.Status)
		return view, nil
	}

	view.CompensationReason = CompensationReasonCancelled
	compensation := SagaStepView{Kind: orderv1.SagaStepKind_SAGA_STEP_KIND_COMPENSATION}
	if len(reservations) == 0 {
		compensation.Status = orderv1.SagaStepStatus_SAGA_STEP_STATUS_SKIPPED
		compensation.Detail = "Không có bản ghi giữ tồn kho để hoàn trả"
		view.CurrentStep = "Đã Hủy (Cancelled)"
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
		compensation.Detail = "Đã hoàn trả toàn bộ tồn kho (ReleaseStock)"
		if writtenOff {
			compensation.Detail = "Hàng mất hoặc hỏng trên đường, không hoàn tồn kho"
		}
		compensation.At = &lastRelease
		view.IsCompensated = true
		view.CurrentStep = "Đã Hoàn Tác (Compensated)"
	} else {
		compensation.Status = orderv1.SagaStepStatus_SAGA_STEP_STATUS_PENDING
		compensation.Detail = "Đơn đã hủy; hoàn trả tồn kho đang chờ thử lại (stock release pending retry)"
		view.ReleasePending = true
		view.CurrentStep = "Đang Hoàn Tác (Compensation pending)"
	}
	view.Steps = append(view.Steps, compensation)
	return view, nil
}

func currentStepFor(st store.OrderStatus) string {
	switch st {
	case store.OrderStatusPending:
		return "3. Chờ Thanh Toán (Awaiting Payment)"
	case store.OrderStatusPaid:
		return "4. Đã Thanh Toán (Paid)"
	case store.OrderStatusShipped:
		return "4. Đang Giao Hàng (Shipped)"
	case store.OrderStatusCompleted:
		return "4. Đơn Hàng Hoàn Tất (Completed)"
	}
	return ""
}
