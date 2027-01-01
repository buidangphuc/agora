package rpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func (h *OrderHandler) GetSagaState(ctx context.Context, req *orderv1.GetSagaStateRequest) (*orderv1.GetSagaStateResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetOrderId() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "order_id is required")
	}
	ord, err := h.svc.GetOrder(ctx, req.GetOrderId())
	if err != nil {
		if errors.Is(err, store.ErrOrderNotFound) {
			return nil, status.Errorf(codes.NotFound, "order not found")
		}
		return nil, h.fail(ctx, err)
	}
	// The buyer or staff only: the saga view exposes another buyer's order state.
	if accessTo(principal, staffperm.OrderView, ord.BuyerID) == refused {
		return nil, status.Error(codes.PermissionDenied, "cannot view another user's saga state")
	}

	return h.sagaStateOf(ctx, ord)
}

// sagaStateOf renders the persisted saga view of an order (order.SagaView).
func (h *OrderHandler) sagaStateOf(ctx context.Context, ord store.Order) (*orderv1.GetSagaStateResponse, error) {
	view, err := h.svc.SagaView(ctx, ord)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	steps := make([]*orderv1.SagaStep, 0, len(view.Steps))
	for _, st := range view.Steps {
		step := &orderv1.SagaStep{Kind: st.Kind, StepStatus: st.Status, Detail: st.Detail}
		if st.At != nil {
			step.Timestamp = timestamppb.New(*st.At)
		}
		steps = append(steps, step)
	}
	return &orderv1.GetSagaStateResponse{
		OrderId:            ord.ID,
		CurrentStep:        view.CurrentStep,
		Steps:              steps,
		IsCompensated:      view.IsCompensated,
		CompensationReason: view.CompensationReason,
	}, nil
}

// ForceFailSaga cancels the order through the normal cancel path (claim, stock
// release, voucher release) and returns the persisted saga view. fail_step must
// be empty, "payment" or "shipping" (checked before any write). success is true
// only when every reservation of the order was released; a parked release answers
// success=false saying the release is pending retry. A shipped order is cancelled
// only when it was not delivered and was handed over more than store.HangsAfter ago.
func (h *OrderHandler) ForceFailSaga(ctx context.Context, req *orderv1.ForceFailSagaRequest) (*orderv1.ForceFailSagaResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if accessTo(principal, staffperm.OrderForceCancel) == refused {
		return nil, status.Error(codes.PermissionDenied, "only staff with order.force_cancel can force-fail the saga")
	}
	if req.GetOrderId() == "" {
		return nil, status.Errorf(codes.InvalidArgument, "order_id is required")
	}
	step := req.GetFailStep()
	switch step {
	case "", "payment", "shipping":
	default:
		return nil, status.Errorf(codes.InvalidArgument, "fail_step must be empty, \"payment\" or \"shipping\", got %q", step)
	}
	if _, err := h.svc.GetOrder(ctx, req.GetOrderId()); err != nil {
		if errors.Is(err, store.ErrOrderNotFound) {
			return nil, status.Error(codes.NotFound, "order not found")
		}
		return nil, h.fail(ctx, err)
	}
	auditStep := step
	if auditStep == "" {
		auditStep = "unspecified"
	}
	var cancelled order.CancelResult
	err = h.gate.Do(ctx, auditx.Event{
		ActorID: principal.ID, Action: auditx.ActionOrderForceFail, TargetType: auditx.TargetOrder, TargetID: req.GetOrderId(),
		Metadata: map[string]string{"fail_step": auditStep},
	}, func(ctx context.Context) error {
		var cerr error
		cancelled, cerr = h.svc.CancelOrderWithReason(ctx, req.GetOrderId(), orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL, store.WithCancelBy(principal.ID))
		return cerr
	})
	if err != nil {
		return nil, h.fail(ctx, err, statusRefusal("order cannot be cancelled in its current status"))
	}
	sagaState, err := h.sagaStateOf(ctx, cancelled.Order)
	if err != nil {
		return nil, err
	}
	if step == "" {
		step = "unspecified"
	}
	if cancelled.ReleasePending {
		return &orderv1.ForceFailSagaResponse{
			Success:   false,
			Message:   "Order cancelled (fail_step=" + step + ") but the stock release is pending retry; it will be retried automatically.",
			SagaState: sagaState,
		}, nil
	}
	return &orderv1.ForceFailSagaResponse{
		Success:   true,
		Message:   "Order cancelled (fail_step=" + step + ") and its stock released.",
		SagaState: sagaState,
	}, nil
}
