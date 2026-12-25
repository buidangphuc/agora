package rpc

import (
	"context"
	"errors"
	"math"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

const (
	reasonXuShort     = "XU_SHORT"
	reasonXuHoldEnded = "XU_HOLD_ENDED"
)

func (h *XuHandler) GetXuBalance(ctx context.Context, req *promotionv1.GetXuBalanceRequest) (*promotionv1.GetXuBalanceResponse, error) {
	if _, err := requireService(ctx, scopePromoReserve); err != nil {
		return nil, err
	}
	if req.GetUserId() == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	account, err := h.store.Get(ctx, req.GetUserId(), h.now())
	if err != nil {
		return nil, fail(ctx, h.logger, err)
	}
	return &promotionv1.GetXuBalanceResponse{BalanceXu: account.Balance}, nil
}

func (h *XuHandler) HoldXu(ctx context.Context, req *promotionv1.HoldXuRequest) (*promotionv1.HoldXuResponse, error) {
	if _, err := requireService(ctx, scopePromoReserve); err != nil {
		return nil, err
	}
	if req.GetCheckoutId() == "" || req.GetUserId() == "" {
		return nil, status.Error(codes.InvalidArgument, "checkout_id and user_id are required")
	}
	shares, err := xuShares(req.GetShares())
	if err != nil {
		return nil, err
	}
	held, err := h.store.Hold(ctx, req.GetCheckoutId(), req.GetUserId(), shares, h.now())
	if err != nil {
		return nil, h.failHold(ctx, err)
	}
	return &promotionv1.HoldXuResponse{HeldXu: held}, nil
}

func xuShares(in []*promotionv1.XuShare) ([]store.XuShare, error) {
	seen := make(map[string]bool, len(in))
	out := make([]store.XuShare, 0, len(in))
	var total int64
	for _, s := range in {
		switch {
		case s.GetOrderId() == "" || seen[s.GetOrderId()]:
			return nil, status.Error(codes.InvalidArgument, "each share needs its own order_id")
		case s.GetAmountXu() < 0 || s.GetAmountXu() > math.MaxInt64-total:
			return nil, status.Error(codes.InvalidArgument, "amount_xu is out of range")
		}
		seen[s.GetOrderId()] = true
		total += s.GetAmountXu()
		out = append(out, store.XuShare{OrderID: s.GetOrderId(), Amount: s.GetAmountXu()})
	}
	return out, nil
}

func (h *XuHandler) BindXu(ctx context.Context, req *promotionv1.BindXuRequest) (*promotionv1.BindXuResponse, error) {
	if _, err := requireService(ctx, scopePromoReserve); err != nil {
		return nil, err
	}
	if req.GetCheckoutId() == "" {
		return nil, status.Error(codes.InvalidArgument, "checkout_id is required")
	}
	if err := h.store.Bind(ctx, req.GetCheckoutId(), h.now()); err != nil {
		return nil, h.failHold(ctx, err)
	}
	return &promotionv1.BindXuResponse{}, nil
}

func (h *XuHandler) ReleaseXu(ctx context.Context, req *promotionv1.ReleaseXuRequest) (*promotionv1.ReleaseXuResponse, error) {
	if _, err := requireService(ctx, scopePromoReserve); err != nil {
		return nil, err
	}
	target := store.XuHoldTarget{CheckoutID: req.GetCheckoutId(), OrderID: req.GetOrderId()}
	if target == (store.XuHoldTarget{}) {
		return nil, status.Error(codes.InvalidArgument, "checkout_id or order_id is required")
	}
	released, err := h.store.Release(ctx, target, h.now())
	if err != nil {
		return nil, h.failHold(ctx, err)
	}
	return &promotionv1.ReleaseXuResponse{ReleasedXu: released}, nil
}

func (h *XuHandler) ReturnXu(ctx context.Context, req *promotionv1.ReturnXuRequest) (*promotionv1.ReturnXuResponse, error) {
	if _, err := requireService(ctx, scopePromoReserve); err != nil {
		return nil, err
	}
	switch {
	case req.GetOrderId() == "" || req.GetRefundKey() == "":
		return nil, status.Error(codes.InvalidArgument, "order_id and refund_key are required")
	case req.GetAmountXu() <= 0:
		return nil, status.Error(codes.InvalidArgument, "amount_xu must be positive")
	}
	returned, err := h.store.Return(ctx, req.GetOrderId(), req.GetRefundKey(), req.GetAmountXu(), h.now())
	if err != nil {
		return nil, h.failHold(ctx, err)
	}
	return &promotionv1.ReturnXuResponse{ReturnedXu: returned}, nil
}

func (h *XuHandler) failHold(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, store.ErrXuShort):
		return xuRefusal("not enough xu", reasonXuShort)
	case errors.Is(err, store.ErrXuHoldEnded):
		return xuRefusal("xu hold ended", reasonXuHoldEnded)
	case errors.Is(err, store.ErrXuHoldMismatch):
		return status.Error(codes.AlreadyExists, "checkout or order already holds other xu")
	case errors.Is(err, store.ErrXuHoldNotFound):
		return status.Error(codes.NotFound, "xu hold not found")
	}
	return fail(ctx, h.logger, err)
}

func xuRefusal(message, reason string) error {
	st, err := status.New(codes.FailedPrecondition, message).WithDetails(&errdetails.ErrorInfo{Domain: "promotion.platform", Reason: reason})
	if err != nil {
		return status.Error(codes.FailedPrecondition, message)
	}
	return st.Err()
}
