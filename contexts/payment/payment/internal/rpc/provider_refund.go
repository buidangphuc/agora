package rpc

import (
	"context"
	"math"
	"strconv"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func (h *Handler) ListProviderRefunds(ctx context.Context, req *paymentv1.ListProviderRefundsRequest) (*paymentv1.ListProviderRefundsResponse, error) {
	if _, err := requireStaff(ctx, staffperm.RefundView); err != nil {
		return nil, err
	}
	wanted := req.GetStatus()
	if _, known := paymentv1.ProviderRefundStatus_name[int32(wanted)]; !known {
		return nil, status.Error(codes.InvalidArgument, "unknown status")
	}
	rows, next, total, err := h.svc.ListProviderRefunds(ctx, wanted, req.GetUnmatchedOnly(), req.GetOrderId(), req.GetPage().GetCursor(),
		pagination.Clamp(int(req.GetPage().GetPageSize()), 20, 100))
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	res := &paymentv1.ListProviderRefundsResponse{Page: &commonv1.PageResponse{NextCursor: next, Total: total}}
	for _, r := range rows {
		res.Refunds = append(res.Refunds, toWireProviderRefund(r))
	}
	return res, nil
}

func (h *Handler) ResolveProviderRefund(ctx context.Context, req *paymentv1.ResolveProviderRefundRequest) (*paymentv1.ResolveProviderRefundResponse, error) {
	principal, err := requireStaff(ctx, staffperm.RefundDecide)
	if err != nil {
		return nil, err
	}
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "id is required")
	}
	var decide func(ctx context.Context, id, note, adminFP string) (store.ProviderRefund, error)
	byHand := false
	switch req.GetResolution() {
	case paymentv1.ProviderRefundResolution_PROVIDER_REFUND_RESOLUTION_RETRY:
		decide = h.svc.RetryProviderRefund
	case paymentv1.ProviderRefundResolution_PROVIDER_REFUND_RESOLUTION_PAID_BY_HAND:
		if strings.TrimSpace(req.GetNote()) == "" {
			return nil, status.Error(codes.InvalidArgument, "note is required to record a payment by hand")
		}
		reference, err := payment.BankReference(req.GetBankReference())
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		byHand = true
		decide = func(ctx context.Context, id, note, adminFP string) (store.ProviderRefund, error) {
			return h.svc.RecordRefundPaidByHand(ctx, id, note, reference, adminFP)
		}
	default:
		return nil, status.Error(codes.InvalidArgument, "resolution must be RETRY or PAID_BY_HAND")
	}
	target, err := h.svc.ProviderRefund(ctx, req.GetId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	var decided store.ProviderRefund
	ev := auditx.Event{
		ActorID:    principal.ID,
		Action:     auditx.ActionPaymentRefundResolve,
		TargetType: auditx.TargetPayment,
		TargetID:   refundAuditTarget(target),
		Metadata: map[string]string{
			"refund_id":  target.ID,
			"resolution": req.GetResolution().String(),
			"amount":     strconv.FormatInt(target.Amount, 10),
			"order_id":   target.OrderID,
		},
	}
	if byHand {
		ev.Metadata["has_bank_reference"] = "true"
	}
	err = h.gate.Do(ctx, ev, func(ctx context.Context) error {
		var derr error
		decided, derr = decide(ctx, target.ID, req.GetNote(), logx.PrincipalFP(principal.ID))
		return derr
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &paymentv1.ResolveProviderRefundResponse{Refund: toWireProviderRefund(decided)}, nil
}

const maxAuditTarget = 64

func refundAuditTarget(r store.ProviderRefund) string {
	if r.PaymentID != "" {
		return r.PaymentID
	}
	return r.ProviderTxnID[:min(len(r.ProviderTxnID), maxAuditTarget)]
}

func toWireProviderRefund(r store.ProviderRefund) *paymentv1.ProviderRefund {
	return &paymentv1.ProviderRefund{
		Id: r.ID, Provider: r.Provider, ProviderTxnId: r.ProviderTxnID, Amount: r.Amount,
		Status: r.Status, OrderId: r.OrderID, UnmatchedReason: r.UnmatchedReason,
		Tries: int32(max(0, min(r.Tries, math.MaxInt32))), LastError: payment.RefundError(r.LastErrorCode), PaidByHand: r.PaidByHand, Note: r.Note, BankReference: r.BankReference,
		CreatedAt: timestamppb.New(r.CreatedAt),
	}
}
