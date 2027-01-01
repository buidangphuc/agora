package rpc

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func (h *Handler) ListSellerDebts(ctx context.Context, req *paymentv1.ListSellerDebtsRequest) (*paymentv1.ListSellerDebtsResponse, error) {
	if _, err := requireStaff(ctx, staffperm.WalletView); err != nil {
		return nil, err
	}
	rows, next, total, err := h.svc.ListOpenDebts(ctx, req.GetPage().GetCursor(), pageSizeOf(req.GetPage()))
	if err != nil {
		return nil, h.failHiding(ctx, err)
	}
	res := &paymentv1.ListSellerDebtsResponse{Page: &commonv1.PageResponse{NextCursor: next, Total: total}}
	for _, d := range rows {
		res.Debts = append(res.Debts, &paymentv1.SellerDebt{
			Id: d.ID, SellerId: d.SellerID, Amount: d.Amount, PeakAmount: d.PeakAmount, Cause: d.Cause, OrderId: d.OrderID,
			OpenedAt: timestamppb.New(d.OpenedAt), OpenPayouts: d.OpenPayouts,
		})
	}
	return res, nil
}
