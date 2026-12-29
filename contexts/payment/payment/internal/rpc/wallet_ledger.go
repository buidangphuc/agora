package rpc

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func sellerAccess(ctx context.Context, requested, staffRead string) (string, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return "", err
	}
	isUser := p.Type == auth.TypeUser
	if requested == "" || requested == p.ID {
		if isUser {
			return p.ID, nil
		}
		if requested == "" {
			return "", status.Error(codes.InvalidArgument, "seller_id is required")
		}
	}
	if staffRead != "" && requested != "" && isStaff(p, staffRead) {
		return requested, nil
	}
	return "", status.Error(codes.PermissionDenied, "not allowed to access this seller's wallet")
}

func requirePayoutScope(ctx context.Context) error {
	if _, err := auth.RequireScopes(ctx, "listing.write"); err != nil {
		if status.Code(err) == codes.PermissionDenied {
			return status.Error(codes.PermissionDenied, "listing.write scope is required to request a payout")
		}
		return err
	}
	return nil
}

func (h *Handler) GetWalletBalance(ctx context.Context, req *paymentv1.GetWalletBalanceRequest) (*paymentv1.GetWalletBalanceResponse, error) {
	sellerID, err := sellerAccess(ctx, req.GetSellerId(), staffperm.WalletView)
	if err != nil {
		return nil, err
	}
	funds, err := h.svc.GetWalletBalance(ctx, sellerID)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &paymentv1.GetWalletBalanceResponse{Balance: funds.Balance, Withdrawable: funds.Withdrawable, Held: funds.HeldOfBalance()}, nil
}

func (h *Handler) ListLedgerEntries(ctx context.Context, req *paymentv1.ListLedgerEntriesRequest) (*paymentv1.ListLedgerEntriesResponse, error) {
	sellerID, err := sellerAccess(ctx, req.GetSellerId(), staffperm.WalletView)
	if err != nil {
		return nil, err
	}
	size := pagination.Clamp(int(req.GetPage().GetPageSize()), 20, 100)
	if size > math.MaxInt32 {
		size = math.MaxInt32
	}
	pageSize := int32(size)
	entries, next, total, err := h.svc.ListLedgerEntries(ctx, sellerID, req.GetPage().GetCursor(), pageSize)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	wire := make([]*paymentv1.WalletEntry, 0, len(entries))
	for _, e := range entries {
		entry, err := toWireLedgerEntry(e)
		if err != nil {
			return nil, h.fail(ctx, err)
		}
		wire = append(wire, entry)
	}
	return &paymentv1.ListLedgerEntriesResponse{
		Entries: wire,
		Page:    &commonv1.PageResponse{NextCursor: next, Total: total},
	}, nil
}

func toWireLedgerEntry(e store.LedgerEntry) (*paymentv1.WalletEntry, error) {
	typ, okType := enumtext.Parse[paymentv1.WalletTransactionType](strings.ToLower(e.Type))
	st, okStatus := enumtext.Parse[paymentv1.WalletEntryStatus](strings.ToLower(e.Status))
	if !okType || !okStatus {
		return nil, fmt.Errorf("ledger entry %s has the unknown type %q or status %q", e.ID, e.Type, e.Status)
	}
	return &paymentv1.WalletEntry{
		Id:          e.ID,
		SellerId:    e.SellerID,
		EntryType:   typ,
		Amount:      e.Amount,
		EntryStatus: st,
		CreatedAt:   timestamppb.New(e.CreatedAt),
		ReferenceId: e.ReferenceID,
	}, nil
}

func (h *Handler) GetOrderSettlement(ctx context.Context, req *paymentv1.GetOrderSettlementRequest) (*paymentv1.GetOrderSettlementResponse, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetOrderId() == "" {
		return nil, status.Error(codes.InvalidArgument, "order_id is required")
	}
	notFound := status.Error(codes.NotFound, "settlement not found")
	v, err := h.svc.GetOrderSettlement(ctx, req.GetOrderId())
	if errors.Is(err, store.ErrNotSettled) {
		return nil, notFound
	}
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	if !isStaff(p, staffperm.WalletView) && (p.Type != auth.TypeUser || p.ID == "" || p.ID != v.SellerID) {
		return nil, notFound
	}
	return &paymentv1.GetOrderSettlementResponse{
		OrderId:            req.GetOrderId(),
		Credited:           v.Credited,
		Commission:         v.Commission,
		CommissionReversed: v.CommissionReversed,
		RefundDeducted:     v.RefundDeducted,
		Net:                v.Net(),
		CommissionRateBps:  v.CommissionRateBps,

		PlatformVoucherClawback: v.PlatformVoucherClawback,
		XuCredited:              v.XuCredited,
		XuClawback:              v.XuClawback,
	}, nil
}
