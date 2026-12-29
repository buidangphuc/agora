package rpc

import (
	"context"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const visibleAccountDigits = 4

func (h *Handler) ListPayouts(ctx context.Context, req *paymentv1.ListPayoutsRequest) (*paymentv1.ListPayoutsResponse, error) {
	if _, err := requireStaff(ctx, staffperm.PayoutView); err != nil {
		return nil, err
	}
	if _, known := paymentv1.PayoutStatus_name[int32(req.GetStatus())]; !known || req.GetStatus() == paymentv1.PayoutStatus_PAYOUT_STATUS_UNSPECIFIED {
		return nil, status.Error(codes.InvalidArgument, "status is required")
	}
	rows, next, total, err := h.svc.ListPayouts(ctx, store.PayoutStatus(req.GetStatus()), req.GetPage().GetCursor(),
		pagination.Clamp(int(req.GetPage().GetPageSize()), 20, 100))
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	wire := make([]*paymentv1.PayoutQueueRow, 0, len(rows))
	for _, r := range rows {
		wire = append(wire, &paymentv1.PayoutQueueRow{
			Payout:        toAdminPayout(r.Payout),
			SellerBalance: r.SellerBalance,
			CanComplete:   r.CanComplete,
			XuIncome:      r.XuIncome,
			XuShareBps:    r.XuShareBps,
			NeedsReview:   r.NeedsReview,
			SellerBanned:  r.SellerBanned,
		})
	}
	return &paymentv1.ListPayoutsResponse{Rows: wire, Page: &commonv1.PageResponse{NextCursor: next, Total: total}}, nil
}

func toAdminPayout(p store.PayoutRequest) *paymentv1.PayoutRequest {
	if p.Status != store.PayoutStatusPending {
		p.AccountNumber = maskAccountNumber(p.AccountNumber)
	}
	return toWirePayout(p)
}

func maskAccountNumber(number string) string {
	if number == store.MaskedText {
		return number
	}
	runes := []rune(number)
	hidden := len(runes) - visibleAccountDigits
	if hidden <= 0 {
		return strings.Repeat("*", len(runes))
	}
	return strings.Repeat("*", hidden) + string(runes[hidden:])
}
