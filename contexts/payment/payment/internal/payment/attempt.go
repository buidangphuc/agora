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

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	MaxOrdersPerAttempt = 20
	attemptLifetime     = 15 * time.Minute
	defaultCheckAfter   = 5 * time.Minute
)

var (
	ErrAttemptNotFound     = store.ErrAttemptNotFound
	ErrOrderCount          = errors.New("order_ids must name 1 to 20 orders")
	ErrMixedCheckout       = errors.New("the orders must belong to one checkout and have one payment method")
	ErrPaymentDeadline     = errors.New("the payment deadline of the order has passed")
	ErrProviderUnavailable = errors.New("payment provider unavailable")
)

type MockOutcome int

const (
	MockPaid MockOutcome = iota + 1
	MockRefused
	MockCallbackLost
	MockWrongAmount
)

type StartedPayment struct {
	Attempt      *store.Attempt
	RedirectURL  string
	PaidOrderIDs []string
}

type ZeroTotalOrder struct {
	OrderID  string
	BuyerID  string
	Currency string
	Method   store.PaymentMethod
}

func (s *Service) StartPayment(ctx context.Context, orderIDs []string, callerID string) (StartedPayment, error) {
	ids := slices.Compact(slices.Sorted(slices.Values(orderIDs)))
	if len(ids) == 0 || len(ids) > MaxOrdersPerAttempt || ids[0] == "" {
		return StartedPayment{}, ErrOrderCount
	}
	now := s.now()
	expiresAt := now.Add(attemptLifetime)
	orders := make([]*orderv1.Order, 0, len(ids))
	for _, id := range ids {
		o, err := s.payableOrder(ctx, id, callerID)
		if err != nil {
			return StartedPayment{}, err
		}
		if due := o.GetPaymentDueAt(); due != nil {
			if !now.Before(due.AsTime()) {
				return StartedPayment{}, ErrPaymentDeadline
			}
			if due.AsTime().Before(expiresAt) {
				expiresAt = due.AsTime()
			}
		}
		orders = append(orders, o)
	}
	if err := s.checkOneCheckout(orders); err != nil {
		return StartedPayment{}, err
	}

	out := StartedPayment{}
	var open []string
	for _, o := range orders {
		tx, err := s.openTransaction(ctx, o)
		if err != nil {
			return StartedPayment{}, err
		}
		switch tx.Status {
		case store.PaymentStatusPending, store.PaymentStatusFailed:
			open = append(open, tx.ID)
		case store.PaymentStatusPaid:
			out.PaidOrderIDs = append(out.PaidOrderIDs, o.GetId())
		case store.PaymentStatusCancelled:
			return StartedPayment{}, ErrPaymentCancelled
		default:
			return StartedPayment{}, ErrPaymentRefunded
		}
	}
	if len(open) == 0 {
		return out, nil
	}
	a, err := s.openAttempt(ctx, open, expiresAt)
	if errors.Is(err, store.ErrNotSettleable) {
		return StartedPayment{}, ErrOrderNotAwaitingPayment
	}
	if err != nil {
		return StartedPayment{}, err
	}
	out.Attempt = &a
	if !a.Confirming {
		out.RedirectURL = a.RedirectURL
	}
	return out, nil
}

func (s *Service) payableOrder(ctx context.Context, orderID, callerID string) (*orderv1.Order, error) {
	resp, err := s.orderClient.GetOrder(ctx, &orderv1.GetOrderRequest{Id: orderID})
	if err != nil {
		return nil, orderLookupError(err)
	}
	o := resp.GetOrder()
	switch {
	case o == nil:
		return nil, ErrOrderNotFound
	case o.GetBuyerId() == "" || o.GetBuyerId() != callerID:
		return nil, ErrNotOrderBuyer
	case o.GetStatus() != orderv1.OrderStatus_ORDER_STATUS_PENDING:
		return nil, ErrInvalidOrderState
	}
	return o, nil
}

func orderLookupError(err error) error {
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded, codes.Canceled:
		return fmt.Errorf("%w: %w", ErrOrderServiceUnavailable, err)
	}
	return fmt.Errorf("%w: %w", ErrOrderNotFound, err)
}

func (s *Service) checkOneCheckout(orders []*orderv1.Order) error {
	first := orders[0]
	for _, o := range orders {
		if !slices.Contains(s.provider.Methods(), store.PaymentMethod(o.GetPaymentMethod())) {
			return ErrPaymentMethodDisabled
		}
		if o.GetPaymentMethod() != first.GetPaymentMethod() || o.GetCurrency() != first.GetCurrency() ||
			(len(orders) > 1 && (o.GetCheckoutId() == "" || o.GetCheckoutId() != first.GetCheckoutId())) {
			return ErrMixedCheckout
		}
	}
	return nil
}

func (s *Service) openTransaction(ctx context.Context, o *orderv1.Order) (store.PaymentTransaction, error) {
	method := store.PaymentMethod(o.GetPaymentMethod())
	if o.GetTotalAmount() == 0 {
		return s.SettleZeroTotal(ctx, ZeroTotalOrder{
			OrderID: o.GetId(), BuyerID: o.GetBuyerId(), Currency: o.GetCurrency(), Method: method,
		})
	}
	tx, err := s.paymentRepo.CreateTransaction(ctx, store.PaymentTransaction{
		OrderID: o.GetId(), BuyerID: o.GetBuyerId(), Amount: o.GetTotalAmount(), Currency: o.GetCurrency(),
		Method: method, Status: store.PaymentStatusPending,
	})
	if err != nil {
		return store.PaymentTransaction{}, fmt.Errorf("create transaction: %w", err)
	}
	return tx, nil
}

func (s *Service) SettleZeroTotal(ctx context.Context, o ZeroTotalOrder) (store.PaymentTransaction, error) {
	tx, err := s.paymentRepo.CreateTransaction(ctx, store.PaymentTransaction{
		OrderID: o.OrderID, BuyerID: o.BuyerID, Currency: o.Currency, Method: o.Method, Status: store.PaymentStatusPending,
	})
	if err != nil {
		return store.PaymentTransaction{}, fmt.Errorf("create transaction: %w", err)
	}
	if tx.Amount != 0 {
		return store.PaymentTransaction{}, ErrInvalidAmount
	}
	settled, err := s.txWriter.SettleTx(ctx, tx.ID, store.PaymentStatusPaid, "", s.settledEvent())
	if errors.Is(err, store.ErrNotSettleable) {
		return s.paymentRepo.GetTransaction(ctx, tx.ID)
	}
	if err != nil {
		return store.PaymentTransaction{}, fmt.Errorf("settle payment: %w", err)
	}
	return settled, nil
}

func (s *Service) openAttempt(ctx context.Context, transactionIDs []string, expiresAt time.Time) (store.Attempt, error) {
	now := s.now()
	a, err := s.attempts.OpenAttempt(ctx, store.NewAttempt{
		Provider: s.provider.Name(), TransactionIDs: transactionIDs,
		Now: now, ExpiresAt: expiresAt, CheckAt: now.Add(s.checkAfter),
	})
	if err != nil {
		return store.Attempt{}, err
	}
	if a.Confirming || a.RedirectURL != "" {
		return a, nil
	}
	started, err := s.provider.Start(ctx, a)
	if err != nil {
		return store.Attempt{}, fmt.Errorf("%w: %w", ErrProviderUnavailable, err)
	}
	if !redirectAllowed(started.RedirectURL, s.provider.RedirectHosts()) {
		return store.Attempt{}, fmt.Errorf("%w: redirect to a host the adapter does not name", ErrProviderUnavailable)
	}
	if err := s.attempts.SetAttemptRedirect(ctx, a.ID, started.ProviderRef, started.RedirectURL); err != nil {
		return store.Attempt{}, err
	}
	a.ProviderRef, a.RedirectURL = started.ProviderRef, started.RedirectURL
	return a, nil
}

func (s *Service) GetPaymentAttempt(ctx context.Context, id string) (store.Attempt, error) {
	a, err := s.attempts.GetAttempt(ctx, id)
	if err != nil {
		return store.Attempt{}, err
	}
	if a.Status == store.AttemptStarted && !a.Confirming && !s.now().Before(a.ExpiresAt) {
		a.Status = store.AttemptExpired
	}
	return a, nil
}

func (s *Service) CompleteMockPayment(ctx context.Context, attemptID string, outcome MockOutcome) (store.Attempt, string, error) {
	mock, ok := s.provider.(*mockProvider)
	if !ok {
		return store.Attempt{}, "", errMockDisabled
	}
	a, err := s.attempts.GetAttempt(ctx, attemptID)
	if err != nil {
		return store.Attempt{}, "", err
	}
	txnID := "mock-" + uuid.NewString()
	var cb Callback
	switch outcome {
	case MockRefused:
		cb = mock.callback(ProviderResult{AttemptID: a.ID, ProviderTxnID: txnID, Amount: a.Amount})
	case MockWrongAmount:
		cb, err = mock.pay(ctx, a.ID, txnID, a.Amount+1)
	default:
		cb, err = mock.pay(ctx, a.ID, txnID, a.Amount)
	}
	if err != nil {
		return store.Attempt{}, "", err
	}
	if outcome != MockCallbackLost {
		if _, err := s.HandleProviderCallback(ctx, MockProviderName, cb); err != nil {
			return store.Attempt{}, "", err
		}
	}
	a, err = s.GetPaymentAttempt(ctx, a.ID)
	return a, cb.Query, err
}
