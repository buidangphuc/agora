package rpc

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func (h *Handler) RequestPayout(ctx context.Context, req *paymentv1.RequestPayoutRequest) (*paymentv1.RequestPayoutResponse, error) {
	sellerID, err := sellerAccess(ctx, req.GetSellerId(), "")
	if err != nil {
		return nil, err
	}
	if err := requirePayoutScope(ctx); err != nil {
		return nil, err
	}
	if req.GetAmount() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "amount must be positive")
	}
	if !payment.ValidPayoutKey(req.GetIdempotencyKey()) {
		return nil, status.Error(codes.InvalidArgument, payment.ErrInvalidPayoutKey.Error())
	}
	bankCode, accountNumber, accountName, from := req.GetBankCode(), req.GetAccountNumber(), req.GetAccountName(), req.GetAccountOfPayoutId()
	if from != "" {
		if bankCode != "" || accountNumber != "" || accountName != "" {
			return nil, status.Error(codes.InvalidArgument, "account_of_payout_id takes the place of bank_code, account_number and account_name")
		}
	} else {
		if bankCode == "" || accountNumber == "" || accountName == "" {
			return nil, status.Error(codes.InvalidArgument, "bank_code, account_number, and account_name are required")
		}
		if !payment.KnownBank(bankCode) {
			return nil, h.fail(ctx, payment.ErrUnknownBank)
		}
		if _, err := payment.AccountNumber(accountNumber); err != nil {
			return nil, h.fail(ctx, err)
		}
		if _, err := payment.AccountName(accountName); err != nil {
			return nil, h.fail(ctx, err)
		}
	}
	if err := h.payout.Require(ctx, sellerID); err != nil {
		return nil, err
	}
	if from != "" {
		source, err := h.svc.PayoutOfSeller(ctx, sellerID, from)
		if err != nil {
			return nil, h.fail(ctx, err)
		}
		bankCode, accountNumber, accountName = source.BankCode, source.AccountNumber, source.AccountName
	}
	payout, err := h.svc.RequestPayout(ctx, sellerID, req.GetAmount(), bankCode, accountNumber, accountName, req.GetIdempotencyKey())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &paymentv1.RequestPayoutResponse{Payout: toWirePayout(payout)}, nil
}

func (h *Handler) ListPayoutHistory(ctx context.Context, req *paymentv1.ListPayoutHistoryRequest) (*paymentv1.ListPayoutHistoryResponse, error) {
	sellerID, err := sellerAccess(ctx, req.GetSellerId(), staffperm.PayoutView)
	if err != nil {
		return nil, err
	}
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	toWire := toWirePayout
	if principal.ID != sellerID {
		toWire = toAdminPayout
	}
	payouts, err := h.svc.ListPayoutHistory(ctx, sellerID)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	wire := make([]*paymentv1.PayoutRequest, 0, len(payouts))
	for _, p := range payouts {
		wire = append(wire, toWire(p))
	}
	return &paymentv1.ListPayoutHistoryResponse{Payouts: wire}, nil
}

func toWirePayout(p store.PayoutRequest) *paymentv1.PayoutRequest {
	return &paymentv1.PayoutRequest{
		Id:            p.ID,
		SellerId:      p.SellerID,
		Amount:        p.Amount,
		BankCode:      p.BankCode,
		AccountNumber: p.AccountNumber,
		AccountName:   p.AccountName,
		Status:        paymentv1.PayoutStatus(p.Status),
		CreatedAt:     timestamppb.New(p.CreatedAt),
		TransferCode:  p.TransferCode,
		Failure:       p.Failure,
		RejectReason:  p.RejectReason,
		ApprovedAt:    wireTime(p.ApprovedAt),
		PaidAt:        wireTime(p.PaidAt),
		ResolvedAt:    wireTime(p.ResolvedAt),
		AccountErased: p.AccountErased,
		Unclaimed:     p.Unclaimed,
	}
}

func wireTime(at time.Time) *timestamppb.Timestamp {
	if at.IsZero() {
		return nil
	}
	return timestamppb.New(at)
}
