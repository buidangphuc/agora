package rpc

import (
	"context"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const callbackScope = "payment.callback"

func (h *Handler) StartPayment(ctx context.Context, req *paymentv1.StartPaymentRequest) (*paymentv1.StartPaymentResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if principal.Type != auth.TypeUser {
		return nil, status.Error(codes.PermissionDenied, "only the order's buyer can pay for it")
	}
	started, err := h.svc.StartPayment(ctx, req.GetOrderIds(), principal.ID)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	res := &paymentv1.StartPaymentResponse{RedirectUrl: started.RedirectURL, PaidOrderIds: started.PaidOrderIDs}
	if started.Attempt != nil {
		res.Attempt = toWireAttempt(*started.Attempt)
	}
	return res, nil
}

func (h *Handler) readableAttempt(ctx context.Context, attemptID string, allowStaff bool) (store.Attempt, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return store.Attempt{}, err
	}
	if attemptID == "" {
		return store.Attempt{}, status.Error(codes.InvalidArgument, "attempt_id is required")
	}
	a, err := h.svc.GetPaymentAttempt(ctx, attemptID)
	if err != nil {
		return store.Attempt{}, h.fail(ctx, err)
	}
	owner := principal.Type == auth.TypeUser && a.BuyerID != "" && principal.ID == a.BuyerID
	if !owner && (!allowStaff || !isStaff(principal, staffperm.PaymentView)) {
		return store.Attempt{}, status.Error(codes.PermissionDenied, "not allowed to access this payment")
	}
	return a, nil
}

func (h *Handler) GetPaymentAttempt(ctx context.Context, req *paymentv1.GetPaymentAttemptRequest) (*paymentv1.GetPaymentAttemptResponse, error) {
	a, err := h.readableAttempt(ctx, req.GetAttemptId(), true)
	if err != nil {
		return nil, err
	}
	return &paymentv1.GetPaymentAttemptResponse{Attempt: toWireAttempt(a)}, nil
}

func (h *Handler) HandleProviderCallback(ctx context.Context, req *paymentv1.HandleProviderCallbackRequest) (*paymentv1.HandleProviderCallbackResponse, error) {
	if _, err := auth.RequireService(ctx, callbackScope); err != nil {
		return nil, err
	}
	header := http.Header{}
	for _, f := range req.GetHeaders() {
		for _, v := range f.GetValues() {
			header.Add(f.GetName(), v)
		}
	}
	answer, err := h.svc.HandleProviderCallback(ctx, req.GetProvider(), payment.Callback{
		Method: req.GetHttpMethod(), Query: req.GetRawQuery(), Header: header, Body: req.GetBody(),
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &paymentv1.HandleProviderCallbackResponse{
		HttpStatus: int32(answer.Status), ContentType: answer.ContentType, Body: answer.Body,
	}, nil
}

var mockOutcomeFromWire = map[paymentv1.MockPaymentOutcome]payment.MockOutcome{
	paymentv1.MockPaymentOutcome_MOCK_PAYMENT_OUTCOME_SUCCESS:       payment.MockPaid,
	paymentv1.MockPaymentOutcome_MOCK_PAYMENT_OUTCOME_FAILURE:       payment.MockRefused,
	paymentv1.MockPaymentOutcome_MOCK_PAYMENT_OUTCOME_CALLBACK_LOST: payment.MockCallbackLost,
	paymentv1.MockPaymentOutcome_MOCK_PAYMENT_OUTCOME_WRONG_AMOUNT:  payment.MockWrongAmount,
}

func (h *Handler) CompleteMockPayment(ctx context.Context, req *paymentv1.CompleteMockPaymentRequest) (*paymentv1.CompleteMockPaymentResponse, error) {
	if _, err := auth.RequirePrincipal(ctx); err != nil {
		return nil, err
	}
	if !h.svc.MockSettlementEnabled() {
		return nil, status.Error(codes.FailedPrecondition, "mock payments are disabled")
	}
	outcome, known := mockOutcomeFromWire[req.GetOutcome()]
	if !known {
		return nil, status.Error(codes.InvalidArgument, "outcome is required")
	}
	owned, err := h.readableAttempt(ctx, req.GetAttemptId(), false)
	if err != nil {
		return nil, err
	}
	a, query, err := h.svc.CompleteMockPayment(ctx, owned.ID, outcome)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &paymentv1.CompleteMockPaymentResponse{Attempt: toWireAttempt(a), CallbackQuery: query}, nil
}

var attemptStatusToWire = map[store.AttemptStatus]paymentv1.PaymentAttemptStatus{
	store.AttemptStarted:    paymentv1.PaymentAttemptStatus_PAYMENT_ATTEMPT_STATUS_STARTED,
	store.AttemptSuperseded: paymentv1.PaymentAttemptStatus_PAYMENT_ATTEMPT_STATUS_SUPERSEDED,
	store.AttemptFailed:     paymentv1.PaymentAttemptStatus_PAYMENT_ATTEMPT_STATUS_FAILED,
	store.AttemptExpired:    paymentv1.PaymentAttemptStatus_PAYMENT_ATTEMPT_STATUS_EXPIRED,
	store.AttemptSettled:    paymentv1.PaymentAttemptStatus_PAYMENT_ATTEMPT_STATUS_SETTLED,
}

func toWireAttempt(a store.Attempt) *paymentv1.PaymentAttempt {
	wire := &paymentv1.PaymentAttempt{
		Id: a.ID, Method: paymentv1.PaymentMethod(a.Method), Amount: a.Amount, Currency: a.Currency,
		Status: attemptStatusToWire[a.Status], Confirming: a.Confirming,
		ExpiresAt: timestamppb.New(a.ExpiresAt), CreatedAt: timestamppb.New(a.CreatedAt),
	}
	for _, it := range a.Items {
		wire.Items = append(wire.Items, &paymentv1.PaymentAttemptItem{
			TransactionId: it.TransactionID, OrderId: it.OrderID, Amount: it.Amount, Status: paymentv1.PaymentStatus(it.Status),
		})
	}
	return wire
}
