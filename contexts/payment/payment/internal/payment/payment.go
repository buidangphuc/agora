package payment

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

// ── Payment Processing ───────────────────────────────────────────────

func (s *Service) PaymentMethods() []store.PaymentMethod {
	return append([]store.PaymentMethod{store.PaymentMethodCOD}, s.provider.Methods()...)
}

func (s *Service) CreatePayment(
	ctx context.Context,
	orderID string,
	callerID string,
) (store.PaymentTransaction, string, error) {
	if orderID == "" {
		return store.PaymentTransaction{}, "", errors.New("order id is required")
	}

	// 1. Fetch order details from the order service
	orderResp, err := s.orderClient.GetOrder(ctx, &orderv1.GetOrderRequest{Id: orderID})
	if err != nil {
		switch status.Code(err) {
		case codes.Unavailable, codes.DeadlineExceeded, codes.Canceled:
			return store.PaymentTransaction{}, "", fmt.Errorf("%w: %w", ErrOrderServiceUnavailable, err)
		}
		return store.PaymentTransaction{}, "", fmt.Errorf("%w: %w", ErrOrderNotFound, err)
	}
	order := orderResp.GetOrder()
	if order == nil {
		return store.PaymentTransaction{}, "", ErrOrderNotFound
	}
	// Only the order's buyer may open a payment for it. The transaction's buyer is
	// the order's buyer as reported by the order service, never the request's claim.
	buyerID := order.GetBuyerId()
	if buyerID == "" || buyerID != callerID {
		return store.PaymentTransaction{}, "", ErrNotOrderBuyer
	}
	if order.GetStatus() != orderv1.OrderStatus_ORDER_STATUS_PENDING {
		return store.PaymentTransaction{}, "", ErrInvalidOrderState
	}

	// 2. Check if a transaction already exists for this order
	paymentURL := fmt.Sprintf("/checkout/pay/%s", orderID)
	existing, err := s.paymentRepo.GetTransactionByOrderID(ctx, orderID)
	switch {
	case err == nil:
		return existing, paymentURL, nil
	case !errors.Is(err, store.ErrTransactionNotFound):
		return store.PaymentTransaction{}, "", fmt.Errorf("lookup transaction: %w", err)
	}

	// 3. Create a new pending transaction
	method := store.PaymentMethod(order.GetPaymentMethod())
	if !slices.Contains(s.provider.Methods(), method) {
		return store.PaymentTransaction{}, "", ErrPaymentMethodDisabled
	}
	tx := store.PaymentTransaction{
		OrderID:  orderID,
		BuyerID:  buyerID,
		Amount:   order.GetTotalAmount(),
		Currency: order.GetCurrency(),
		Method:   method,
		Status:   store.PaymentStatusPending,
	}

	saved, err := s.paymentRepo.CreateTransaction(ctx, tx)
	if err != nil {
		return store.PaymentTransaction{}, "", fmt.Errorf("create transaction: %w", err)
	}

	return saved, paymentURL, nil
}

// GetPayment returns the transaction by id or by order id, with its refunds.
func (s *Service) GetPayment(ctx context.Context, id string, orderID string) (store.PaymentTransaction, error) {
	var (
		tx  store.PaymentTransaction
		err error
	)
	switch {
	case id != "":
		tx, err = s.paymentRepo.GetTransaction(ctx, id)
	case orderID != "":
		tx, err = s.paymentRepo.GetTransactionByOrderID(ctx, orderID)
	default:
		return store.PaymentTransaction{}, errors.New("transaction id or order id required")
	}
	if err != nil {
		return store.PaymentTransaction{}, err
	}
	return s.withRefunds(ctx, tx)
}

func (s *Service) MockSettlementEnabled() bool {
	_, mock := s.provider.(*mockProvider)
	return mock
}

var errMockDisabled = status.Error(codes.FailedPrecondition, "mock payments are disabled")

func (s *Service) ProcessMockPayment(
	ctx context.Context,
	transactionID string,
	simulateSuccess bool,
) (store.PaymentTransaction, bool, string, error) {
	refuse := func(err error) (store.PaymentTransaction, bool, string, error) {
		return store.PaymentTransaction{}, false, "", err
	}
	mock, ok := s.provider.(*mockProvider)
	if !ok {
		return refuse(errMockDisabled)
	}
	tx, err := s.paymentRepo.GetTransaction(ctx, transactionID)
	if err != nil {
		return refuse(ErrTransactionNotFound)
	}
	switch tx.Status {
	case store.PaymentStatusPending, store.PaymentStatusFailed:
	default:
		return mockAnswer(tx)
	}
	if simulateSuccess {
		if err := s.requirePayableOrder(ctx, tx); err != nil {
			if errors.Is(err, ErrOrderNotAwaitingPayment) {
				if paid, ok, msg, rerr := s.lostSettleRace(ctx, tx.ID); rerr == nil && ok {
					return paid, true, msg, nil
				}
			}
			return refuse(err)
		}
		if tx.Amount == 0 {
			settled, err := s.SettleZeroTotal(ctx, ZeroTotalOrder{OrderID: tx.OrderID, BuyerID: tx.BuyerID, Currency: tx.Currency, Method: tx.Method})
			if err != nil {
				return refuse(err)
			}
			return settled, true, mockPaidMessage, nil
		}
	}
	a, err := s.openAttempt(ctx, []string{tx.ID}, s.now().Add(attemptLifetime))
	if errors.Is(err, store.ErrNotSettleable) {
		return s.lostSettleRace(ctx, tx.ID)
	}
	if err != nil {
		return refuse(err)
	}
	if !a.Covers([]string{tx.ID}) {
		return refuse(ErrOrderServiceUnavailable)
	}
	cb := mock.callback(ProviderResult{AttemptID: a.ID, ProviderTxnID: "MOCK-FAIL-REJECTED", Amount: a.Amount})
	if simulateSuccess {
		if cb, err = mock.pay(ctx, a.ID, "mock-"+tx.ID, a.Amount); err != nil {
			return refuse(err)
		}
	}
	res, err := mock.VerifyCallback(ctx, cb)
	if err != nil {
		return refuse(err)
	}
	if _, err := s.applyProviderResult(ctx, res); err != nil {
		return refuse(err)
	}
	cur, err := s.paymentRepo.GetTransaction(ctx, tx.ID)
	if err != nil {
		return refuse(err)
	}
	switch {
	case simulateSuccess && cur.Status == store.PaymentStatusPaid && cur.ProviderReference == res.ProviderTxnID:
		return cur, true, mockPaidMessage, nil
	case !simulateSuccess && cur.Status == store.PaymentStatusFailed:
		return cur, false, "Giao dịch thanh toán bị từ chối.", nil
	case cur.Status == store.PaymentStatusPending || cur.Status == store.PaymentStatusFailed:
		return refuse(ErrOrderNotAwaitingPayment)
	}
	return mockAnswer(cur)
}

const mockPaidMessage = "Thanh toán giả lập thành công!"

func (s *Service) requirePayableOrder(ctx context.Context, tx store.PaymentTransaction) error {
	resp, err := s.orderClient.GetOrder(ctx, &orderv1.GetOrderRequest{Id: tx.OrderID})
	if err != nil {
		return orderLookupError(err)
	}
	switch resp.GetOrder().GetStatus() {
	case orderv1.OrderStatus_ORDER_STATUS_PENDING:
		return nil
	case orderv1.OrderStatus_ORDER_STATUS_CANCELLED:
		if err := s.VoidCancelledOrder(ctx, tx.OrderID); err != nil {
			return err
		}
		return ErrPaymentCancelled
	default:
		return ErrOrderNotAwaitingPayment
	}
}

func mockAnswer(tx store.PaymentTransaction) (store.PaymentTransaction, bool, string, error) {
	switch tx.Status {
	case store.PaymentStatusPaid:
		return tx, true, "Đơn hàng đã được thanh toán trước đó", nil
	case store.PaymentStatusCancelled:
		return store.PaymentTransaction{}, false, "", ErrPaymentCancelled
	default:
		return store.PaymentTransaction{}, false, "", ErrPaymentRefunded
	}
}

func (s *Service) lostSettleRace(ctx context.Context, txID string) (store.PaymentTransaction, bool, string, error) {
	cur, err := s.paymentRepo.GetTransaction(ctx, txID)
	if err != nil {
		return store.PaymentTransaction{}, false, "", err
	}
	return mockAnswer(cur)
}

func (s *Service) settledEvent() store.SettleFn {
	return func(settled store.PaymentTransaction) (outbox.Row, error) {
		eventID := uuid.NewString()
		payload, err := events.BuildPaymentSettledEnvelope(
			eventID,
			settled.ID,
			settled.OrderID,
			settled.BuyerID,
			paymentv1.PaymentStatus(settled.Status),
			time.Now().UTC(),
			"",
		)
		if err != nil {
			return outbox.Row{}, err
		}
		return outbox.Row{
			EventID:       eventID,
			AggregateType: "Payment",
			AggregateID:   settled.OrderID,
			EventType:     events.PaymentSettledEventType,
			Payload:       payload,
		}, nil
	}
}

// ── Refund Payment ───────────────────────────────────────────────────

// FindTransaction resolves a payment reference that is either a transaction id or
// an order id (the form the RMA flow uses).
func (s *Service) FindTransaction(ctx context.Context, paymentID string) (store.PaymentTransaction, error) {
	tx, err := s.paymentRepo.GetTransaction(ctx, paymentID)
	if err != nil {
		tx, err = s.paymentRepo.GetTransactionByOrderID(ctx, paymentID)
		if err != nil {
			return store.PaymentTransaction{}, ErrTransactionNotFound
		}
	}
	return tx, nil
}

// OrderSellerID returns the seller of an order as reported by the order service.
func (s *Service) OrderSellerID(ctx context.Context, orderID string) (string, error) {
	resp, err := s.orderClient.GetOrder(ctx, &orderv1.GetOrderRequest{Id: orderID})
	if err != nil {
		// an unreachable order service is not a missing order: say so (503), never 404
		switch status.Code(err) {
		case codes.Unavailable, codes.DeadlineExceeded, codes.Canceled:
			return "", fmt.Errorf("%w: %w", ErrOrderServiceUnavailable, err)
		}
		return "", fmt.Errorf("%w: %w", ErrOrderNotFound, err)
	}
	if resp.GetOrder() == nil {
		return "", ErrOrderNotFound
	}
	return resp.GetOrder().GetSellerId(), nil
}
