package rpc

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const (
	holdOpenScope = "order.dispute_hold"
	holdIDLimit   = 64
	holdNoteLimit = 500
)

func (h *OrderHandler) OpenDisputeHold(ctx context.Context, req *orderv1.OpenDisputeHoldRequest) (*orderv1.OpenDisputeHoldResponse, error) {
	if _, err := auth.RequireService(ctx, holdOpenScope); err != nil {
		return nil, err
	}
	ask := store.HoldAsk{ReturnID: req.GetReturnId(), OrderID: req.GetOrderId(), DisputeID: req.GetDisputeId(), BuyerID: req.GetBuyerId()}
	for _, id := range []string{ask.ReturnID, ask.OrderID, ask.DisputeID, ask.BuyerID} {
		if id == "" || utf8.RuneCountInString(id) > holdIDLimit {
			return nil, status.Error(codes.InvalidArgument, "return_id, order_id, dispute_id and buyer_id take 1 to 64 characters")
		}
	}
	answer, err := h.svc.OpenDisputeHold(ctx, ask)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &orderv1.OpenDisputeHoldResponse{SellerId: answer.SellerID, AwardLimit: answer.Award.Limit, AwardFixed: answer.Award.Fixed}, nil
}

func (h *OrderHandler) CloseDisputeHold(ctx context.Context, req *orderv1.CloseDisputeHoldRequest) (*orderv1.CloseDisputeHoldResponse, error) {
	principal, err := requireStaff(ctx, staffperm.DisputeDecide)
	if err != nil {
		return nil, err
	}
	if req.GetReturnId() == "" {
		return nil, status.Error(codes.InvalidArgument, "return_id is required")
	}
	note := strings.TrimSpace(req.GetNote())
	if note == "" {
		return nil, status.Error(codes.InvalidArgument, "note takes 1 to 500 characters")
	}
	if utf8.RuneCountInString(note) > holdNoteLimit {
		return nil, h.fail(ctx, errNoteTooLong, noteTooLongRefusal("note takes 1 to 500 characters", holdNoteLimit))
	}
	ret, err := h.loadReturn(ctx, req.GetReturnId())
	if err != nil {
		return nil, err
	}
	open := ret.Holds.Open()
	if open == nil || !store.HoldClosable(*open, time.Now()) {
		return nil, h.fail(ctx, store.ErrHoldNotClosable)
	}
	err = h.gate.Do(ctx, auditx.Event{
		ActorID: principal.ID, Action: auditx.ActionReturnDisputeHoldClose, TargetType: auditx.TargetReturnRequest, TargetID: ret.ID,
		Metadata: map[string]string{"order_id": ret.OrderID, "dispute_id": open.DisputeID},
	}, func(ctx context.Context) error {
		return h.svc.CloseDisputeHold(ctx, ret.ID, note)
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &orderv1.CloseDisputeHoldResponse{}, nil
}
