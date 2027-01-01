package rpc

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func (h *OrderHandler) RetryUndoBooking(ctx context.Context, req *orderv1.RetryUndoBookingRequest) (*orderv1.RetryUndoBookingResponse, error) {
	principal, err := requireStaff(ctx, staffperm.RefundDecide)
	if err != nil {
		return nil, err
	}
	id := req.GetUndoId()
	if id == "" {
		return nil, status.Error(codes.InvalidArgument, "undo_id is required")
	}
	undo, err := h.svc.GetUndoState(ctx, id)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	if !undo.Repeatable {
		return nil, h.fail(ctx, store.ErrUndoNotRepeatable)
	}
	var state paymentv1.UndoBookingState
	err = h.gate.Do(ctx, auditx.Event{
		ActorID: principal.ID, Action: auditx.ActionOrderUndoRetry, TargetType: auditx.TargetOrder, TargetID: undo.OrderID,
		Metadata: map[string]string{"undo_id": id, "booking_state": enumtext.Of(undo.Booking), "answer_code": undo.Code},
	}, func(ctx context.Context) error {
		var rerr error
		state, rerr = h.svc.RetryUndo(ctx, id, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_STAFF, ID: principal.ID})
		return rerr
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &orderv1.RetryUndoBookingResponse{UndoId: id, BookingState: state}, nil
}
