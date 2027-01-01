package rpc

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func (h *Handler) ListReconciliationItems(ctx context.Context, req *paymentv1.ListReconciliationItemsRequest) (*paymentv1.ListReconciliationItemsResponse, error) {
	if _, err := requireStaff(ctx, staffperm.WalletAdjust); err != nil {
		return nil, err
	}
	filter := store.ItemFilter{SellerID: req.GetSellerId(), OrderID: req.GetOrderId()}
	rows, next, total, err := h.svc.ListOpenItems(ctx, filter, req.GetPage().GetCursor(), pageSizeOf(req.GetPage()))
	if err != nil {
		return nil, h.failHiding(ctx, err, filter.SellerID, filter.OrderID)
	}
	res := &paymentv1.ListReconciliationItemsResponse{Page: &commonv1.PageResponse{NextCursor: next, Total: total}}
	for _, it := range rows {
		res.Items = append(res.Items, &paymentv1.OpenReconciliationItem{
			Item: toWireSubject(it.ReconciliationSubject), SellerId: it.SellerID, OrderId: it.OrderID, ProposedAmount: it.Amount,
			BookingMissing: it.BookingMissing, CompareAgain: it.CompareAgain, FirstSeen: timestamppb.New(it.FirstSeen),
			AccountErased: it.AccountErased, OtherItemFirst: it.OtherItemFirst,
		})
	}
	return res, nil
}
