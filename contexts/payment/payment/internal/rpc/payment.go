package rpc

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpcerr"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

type PayoutGate interface {
	Require(ctx context.Context, sellerID string) error
}

type Handler struct {
	paymentv1.UnimplementedPaymentServiceServer

	svc    *payment.Service
	gate   *auditx.Gate
	payout PayoutGate
	logger *slog.Logger
	errs   grpcx.ErrorTable
}

func NewHandler(svc *payment.Service, gate *auditx.Gate, payoutGate PayoutGate, logger *slog.Logger) (*Handler, error) {
	if svc == nil {
		return nil, errors.New("rpc: payment service is required")
	}
	if gate == nil {
		return nil, errors.New("rpc: audit gate is required")
	}
	if payoutGate == nil {
		return nil, errors.New("rpc: payout gate is required")
	}
	if logger == nil {
		return nil, errors.New("rpc: logger is required")
	}
	errs, err := grpcx.NewErrorTable(errorRules()...)
	if err != nil {
		return nil, err
	}
	return &Handler{svc: svc, gate: gate, payout: payoutGate, logger: logger, errs: errs}, nil
}

func errorRules() []grpcx.Rule {
	return []grpcx.Rule{
		grpcx.Rule{Target: payment.ErrFundsOnHold, Code: codes.FailedPrecondition, Message: payment.ErrFundsOnHold.Error(), Reason: rpcerr.ReasonFundsOnHold, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrInsufficientBalance, Code: codes.FailedPrecondition, Message: "insufficient wallet balance", Reason: rpcerr.ReasonInsufficientBalance, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrPaymentMethodDisabled, Code: codes.FailedPrecondition, Message: "payment method is not available", Reason: rpcerr.ReasonMethodDisabled, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrPayoutNotResolvable, Code: codes.FailedPrecondition, Message: "payout is not pending", Reason: rpcerr.ReasonPayoutNotPending, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrSellerBalanceShort, Code: codes.FailedPrecondition, Message: "seller balance does not cover the payout", Reason: rpcerr.ReasonSellerBalanceShort, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrSellerBanned, Code: codes.FailedPrecondition, Message: payment.ErrSellerBanned.Error(), Reason: rpcerr.ReasonSellerBanned, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrRefundNotFailed, Code: codes.FailedPrecondition, Message: "refund has not failed", Reason: rpcerr.ReasonRefundNotFailed, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrRefundAlreadyPaid, Code: codes.FailedPrecondition, Message: "the provider paid this refund or is still paying it", Reason: rpcerr.ReasonRefundAlreadyPaid, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrOrderNotFound, Code: codes.NotFound, Message: "order not found"},
		grpcx.Rule{Target: payment.ErrTransactionNotFound, Code: codes.NotFound, Message: "transaction not found"},
		grpcx.Rule{Target: payment.ErrNotOrderBuyer, Code: codes.PermissionDenied, Message: "only the order's buyer can pay for it"},
		grpcx.Rule{Target: payment.ErrInvalidOrderState, Code: codes.FailedPrecondition, Reason: rpcerr.ReasonOrderNotAwaiting, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrPaymentRefunded, Code: codes.FailedPrecondition, Reason: rpcerr.ReasonOrderNotAwaiting, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrPaymentCancelled, Code: codes.FailedPrecondition, Reason: rpcerr.ReasonOrderNotAwaiting, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrOrderNotAwaitingPayment, Code: codes.FailedPrecondition, Message: "order is not awaiting payment", Reason: rpcerr.ReasonOrderNotAwaiting, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrAttemptNotFound, Code: codes.NotFound, Message: "payment attempt not found"},
		grpcx.Rule{Target: payment.ErrOrderCount, Code: codes.InvalidArgument, Message: payment.ErrOrderCount.Error()},
		grpcx.Rule{Target: payment.ErrMixedCheckout, Code: codes.FailedPrecondition, Message: payment.ErrMixedCheckout.Error(), Reason: rpcerr.ReasonCheckoutMixed, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrPaymentDeadline, Code: codes.FailedPrecondition, Message: payment.ErrPaymentDeadline.Error(), Reason: rpcerr.ReasonDeadlinePassed, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrProviderUnavailable, Code: codes.Unavailable, Message: "payment provider unavailable"},
		grpcx.Rule{Target: payment.ErrUnknownProvider, Code: codes.NotFound, Message: "unknown payment provider"},
		grpcx.Rule{Target: payment.ErrProviderRefundNotFound, Code: codes.NotFound, Message: "refund not found"},
		grpcx.Rule{Target: payment.ErrRefundNoteRequired, Code: codes.InvalidArgument, Message: payment.ErrRefundNoteRequired.Error()},
		grpcx.Rule{Target: payment.ErrRefundNoteTooLong, Code: codes.InvalidArgument, Message: payment.ErrRefundNoteTooLong.Error()},
		grpcx.Rule{Target: payment.ErrBankReference, Code: codes.InvalidArgument, Message: payment.ErrBankReference.Error()},
		grpcx.Rule{Target: payment.ErrPayoutNotFound, Code: codes.NotFound, Message: "payout not found"},
		grpcx.Rule{Target: payment.ErrInvalidPayoutOutcome, Code: codes.InvalidArgument, Message: "outcome must be COMPLETED or REJECTED"},
		grpcx.Rule{Target: payment.ErrResolutionReasonTooLong, Code: codes.InvalidArgument, Message: "reason must be at most 200 characters"},
		grpcx.Rule{Target: payment.ErrUnknownBank, Code: codes.InvalidArgument, Reason: rpcerr.ReasonBankNotSupported, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrInvalidPayoutKey, Code: codes.InvalidArgument, Message: payment.ErrInvalidPayoutKey.Error()},
		grpcx.Rule{Target: payment.ErrOrderServiceUnavailable, Code: codes.Unavailable},
		grpcx.Rule{Target: payment.ErrInvalidAmount, Code: codes.InvalidArgument},
		grpcx.Rule{Target: payment.ErrPayoutKeyConflict, Code: codes.AlreadyExists, Message: "idempotency_key was already used with a different amount", Reason: rpcerr.ReasonPayoutKeyTaken, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrPayoutEntryMissing, Code: codes.FailedPrecondition, Message: "payout has no pending ledger entry", Reason: rpcerr.ReasonPayoutNotBooked, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrFeeReferenceConflict, Code: codes.AlreadyExists, Message: "reference_id was already used with a different amount", Reason: rpcerr.ReasonFeeReferenceTaken, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrMockDisabled, Code: codes.FailedPrecondition, Reason: rpcerr.ReasonMockDisabled, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrNoProvider, Code: codes.FailedPrecondition, Reason: rpcerr.ReasonProviderMissing, Domain: rpcerr.Domain},
		grpcx.Rule{Target: payment.ErrInvalidPageToken, Code: codes.InvalidArgument, Message: "invalid page cursor"},
	}
}

func Register(srv *grpc.Server, h *Handler) {
	paymentv1.RegisterPaymentServiceServer(srv, h)
}

func (h *Handler) fail(ctx context.Context, err error) error {
	return grpcx.Status(ctx, h.logger, err, h.errs)
}

func (h *Handler) ListPaymentMethods(context.Context, *paymentv1.ListPaymentMethodsRequest) (*paymentv1.ListPaymentMethodsResponse, error) {
	res := &paymentv1.ListPaymentMethodsResponse{}
	for _, m := range h.svc.PaymentMethods() {
		res.Methods = append(res.Methods, paymentv1.PaymentMethod(m))
	}
	return res, nil
}

func (h *Handler) CreatePayment(ctx context.Context, req *paymentv1.CreatePaymentRequest) (*paymentv1.CreatePaymentResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetOrderId() == "" {
		return nil, status.Error(codes.InvalidArgument, "order_id is required")
	}
	tx, url, err := h.svc.CreatePayment(ctx, req.GetOrderId(), principal.ID)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &paymentv1.CreatePaymentResponse{Transaction: toWireTransaction(tx), PaymentUrl: url}, nil
}

func isStaff(p auth.Principal, permission string) bool {
	return p.Type == auth.TypeUser && p.HasScope(permission)
}

func requireStaff(ctx context.Context, permission string) (auth.Principal, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return auth.Principal{}, err
	}
	if !isStaff(p, permission) {
		return auth.Principal{}, status.Error(codes.PermissionDenied, "missing staff permission")
	}
	return p, nil
}

func requireBuyer(p auth.Principal, buyerID string) error {
	if p.Type == auth.TypeUser && buyerID != "" && p.ID == buyerID {
		return nil
	}
	return status.Error(codes.PermissionDenied, "not allowed to access this payment")
}

func (h *Handler) requirePaymentReader(ctx context.Context, p auth.Principal, tx store.PaymentTransaction) error {
	if isStaff(p, staffperm.PaymentView) || requireBuyer(p, tx.BuyerID) == nil {
		return nil
	}
	if p.Type != auth.TypeUser || p.ID == "" {
		return status.Error(codes.PermissionDenied, "not allowed to access this payment")
	}
	sellerID, err := h.svc.OrderSellerID(ctx, tx.OrderID)
	if err != nil {
		return h.fail(ctx, err)
	}
	if sellerID == "" || sellerID != p.ID {
		return status.Error(codes.PermissionDenied, "not allowed to access this payment")
	}
	return nil
}

func (h *Handler) GetPayment(ctx context.Context, req *paymentv1.GetPaymentRequest) (*paymentv1.GetPaymentResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetId() == "" && req.GetOrderId() == "" {
		return nil, status.Error(codes.InvalidArgument, "transaction id or order id required")
	}
	tx, err := h.svc.GetPayment(ctx, req.GetId(), req.GetOrderId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	if err := h.requirePaymentReader(ctx, principal, tx); err != nil {
		return nil, err
	}
	return &paymentv1.GetPaymentResponse{Transaction: toWireTransaction(tx)}, nil
}

func (h *Handler) ProcessMockPayment(ctx context.Context, req *paymentv1.ProcessMockPaymentRequest) (*paymentv1.ProcessMockPaymentResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if !h.svc.MockSettlementEnabled() {
		return nil, h.fail(ctx, payment.ErrMockDisabled)
	}
	if req.GetTransactionId() == "" {
		return nil, status.Error(codes.InvalidArgument, "transaction_id is required")
	}
	existing, err := h.svc.GetPayment(ctx, req.GetTransactionId(), "")
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	if err := requireBuyer(principal, existing.BuyerID); err != nil {
		return nil, err
	}
	tx, success, msg, err := h.svc.ProcessMockPayment(ctx, req.GetTransactionId(), req.GetSimulateSuccess())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &paymentv1.ProcessMockPaymentResponse{Transaction: toWireTransaction(tx), Success: success, Message: msg}, nil
}

func (h *Handler) GetSellerWallet(ctx context.Context, req *paymentv1.GetSellerWalletRequest) (*paymentv1.GetSellerWalletResponse, error) {
	sellerID, err := sellerAccess(ctx, req.GetSellerId(), staffperm.WalletView)
	if err != nil {
		return nil, err
	}
	wallet, err := h.svc.GetSellerWallet(ctx, sellerID)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &paymentv1.GetSellerWalletResponse{Wallet: toWireWallet(wallet)}, nil
}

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
	if req.GetBankCode() == "" || req.GetAccountNumber() == "" || req.GetAccountName() == "" {
		return nil, status.Error(codes.InvalidArgument, "bank_code, account_number, and account_name are required")
	}
	if !payment.KnownBank(req.GetBankCode()) {
		return nil, h.fail(ctx, payment.ErrUnknownBank)
	}
	if err := h.payout.Require(ctx, sellerID); err != nil {
		return nil, err
	}
	payout, err := h.svc.RequestPayout(ctx, sellerID, req.GetAmount(), req.GetBankCode(), req.GetAccountNumber(), req.GetAccountName(), req.GetIdempotencyKey())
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

func toWireTransaction(t store.PaymentTransaction) *paymentv1.PaymentTransaction {
	return &paymentv1.PaymentTransaction{
		Id:                t.ID,
		OrderId:           t.OrderID,
		BuyerId:           t.BuyerID,
		Amount:            t.Amount,
		Currency:          t.Currency,
		Method:            paymentv1.PaymentMethod(t.Method),
		Status:            paymentv1.PaymentStatus(t.Status),
		ProviderReference: t.ProviderReference,
		CreatedAt:         timestamppb.New(t.CreatedAt),
		UpdatedAt:         timestamppb.New(t.UpdatedAt),
		RefundedAmount:    t.RefundedAmount,
		XuAmount:          t.XuAmount,
		RefundedXu:        t.RefundedXu,
		Refunds:           toWireRefunds(t.Refunds),
	}
}

var refundSourceToWire = map[string]paymentv1.PaymentRefundSource{
	store.RefundSourceSellerOrAdmin: paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_SELLER_OR_ADMIN,
	store.RefundSourceReturn:        paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_RETURN,
	store.RefundSourceOrderCancel:   paymentv1.PaymentRefundSource_PAYMENT_REFUND_SOURCE_ORDER_CANCEL,
}

func toWireRefunds(rs []store.Refund) []*paymentv1.PaymentRefund {
	if len(rs) == 0 {
		return nil
	}
	out := make([]*paymentv1.PaymentRefund, 0, len(rs))
	for _, r := range rs {
		out = append(out, &paymentv1.PaymentRefund{
			Id:              r.ID,
			Source:          refundSourceToWire[r.Source],
			SourceId:        r.SourceID,
			RequestedAmount: r.RequestedAmount,
			Amount:          r.Amount,
			XuAmount:        r.XuAmount,
			Reason:          r.Reason,
			CreatedAt:       timestamppb.New(r.CreatedAt),
			ProviderStatus:  r.ProviderStatus,
		})
	}
	return out
}

func toWireWallet(w store.SellerWallet) *paymentv1.SellerWallet {
	return &paymentv1.SellerWallet{
		Id:        w.ID,
		SellerId:  w.SellerID,
		Balance:   w.Balance,
		Currency:  w.Currency,
		UpdatedAt: timestamppb.New(w.UpdatedAt),
	}
}

func toWirePayout(p store.PayoutRequest) *paymentv1.PayoutRequest {
	wire := &paymentv1.PayoutRequest{
		Id:            p.ID,
		SellerId:      p.SellerID,
		Amount:        p.Amount,
		BankCode:      p.BankCode,
		AccountNumber: p.AccountNumber,
		AccountName:   p.AccountName,
		Status:        paymentv1.PayoutStatus(p.Status),
		CreatedAt:     timestamppb.New(p.CreatedAt),

		ResolutionReason: p.ResolutionReason,
	}
	if !p.ResolvedAt.IsZero() {
		wire.ResolvedAt = timestamppb.New(p.ResolvedAt)
	}
	return wire
}
