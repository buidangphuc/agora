package payment

import (
	"context"
	"errors"
	"fmt"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	receiptRetryAfter = time.Minute
	attemptCloseGrace = 15 * time.Minute
	sweepBatch        = 100

	providerCallTimeout = 20 * time.Second
)

var ErrUnknownProvider = errors.New("unknown payment provider")

func (s *Service) HandleProviderCallback(ctx context.Context, provider string, cb Callback) (CallbackAnswer, error) {
	if provider == "" || provider != s.provider.Name() {
		return CallbackAnswer{}, ErrUnknownProvider
	}
	res, err := s.provider.VerifyCallback(ctx, cb)
	if err != nil || !res.valid() {
		s.logger.WarnContext(ctx, "provider callback refused", "provider", provider)
		return s.provider.Ack(AckRejected), nil
	}
	received, err := s.applyProviderResult(ctx, res)
	switch {
	case err != nil && !received:
		s.logger.ErrorContext(ctx, "provider callback not stored", "provider", provider, "attempt_id", res.AttemptID, "err", err)
		return s.provider.Ack(AckRetry), nil
	case err != nil:
		s.logger.WarnContext(ctx, "provider money received, orders not updated yet", "provider", provider, "attempt_id", res.AttemptID, "err", err)
	}
	return s.provider.Ack(AckAccepted), nil
}

func (s *Service) applyProviderResult(ctx context.Context, res ProviderResult) (received bool, err error) {
	now := s.now()
	if !res.Paid {
		if err := s.attempts.FailAttempt(ctx, res.AttemptID, res.ProviderTxnID, now); err != nil {
			return false, err
		}
		return true, nil
	}
	r, err := s.attempts.RecordReceipt(ctx, store.Receipt{
		Provider: s.provider.Name(), ProviderTxnID: res.ProviderTxnID, AttemptID: res.AttemptID, Amount: res.Amount, ReceivedAt: now,
	}, now.Add(receiptRetryAfter))
	if err != nil {
		return false, err
	}
	if r.AttemptID != res.AttemptID || r.Amount != res.Amount {
		s.logger.ErrorContext(ctx, "provider reported one payment with two different contents",
			"provider", r.Provider, "attempt_id", r.AttemptID, "amount", r.Amount, "reported_amount", res.Amount)
	}
	return true, s.settleReceipt(ctx, r)
}

func (s *Service) settleReceipt(ctx context.Context, r store.Receipt) error {
	if r.Done {
		return nil
	}
	a, err := s.attempts.GetAttempt(ctx, r.AttemptID)
	if err != nil && !errors.Is(err, store.ErrAttemptNotFound) {
		return err
	}
	orders := make(map[string]store.OrderState, len(a.Items))
	for _, it := range a.Items {
		if orders[it.OrderID], err = s.orderState(ctx, it.OrderID); err != nil {
			return err
		}
	}
	if err := s.attempts.SettleReceipt(ctx, store.ReceiptSettlement{
		Provider: r.Provider, ProviderTxnID: r.ProviderTxnID, Orders: orders,
		LastCheckAt: func(expiresAt time.Time) time.Time { return expiresAt.Add(attemptCloseGrace) },
		Event:       s.settledEvent(),
	}); err != nil {
		return fmt.Errorf("settle payment: %w", err)
	}
	return nil
}

func (s *Service) orderState(ctx context.Context, orderID string) (store.OrderState, error) {
	resp, err := s.orderClient.GetOrder(ctx, &orderv1.GetOrderRequest{Id: orderID})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return store.OrderStateOther, nil
		}
		return 0, fmt.Errorf("%w: %w", ErrOrderServiceUnavailable, err)
	}
	switch resp.GetOrder().GetStatus() {
	case orderv1.OrderStatus_ORDER_STATUS_PENDING:
		return store.OrderStatePending, nil
	case orderv1.OrderStatus_ORDER_STATUS_CANCELLED:
		return store.OrderStateCancelled, nil
	case orderv1.OrderStatus_ORDER_STATUS_UNSPECIFIED:
		return 0, fmt.Errorf("%w: order %s has no status", ErrOrderServiceUnavailable, orderID)
	default:
		return store.OrderStateOther, nil
	}
}

func (s *Service) SweepPayments(ctx context.Context) error {
	return errors.Join(s.sweepReceipts(ctx), s.sweepAttempts(ctx))
}

func (s *Service) sweepReceipts(ctx context.Context) error {
	now := s.now()
	receipts, err := s.attempts.ClaimReceipts(ctx, now, now.Add(receiptRetryAfter), sweepBatch)
	errs := []error{err}
	for _, r := range receipts {
		if err := s.settleReceipt(ctx, r); err != nil {
			errs = append(errs, fmt.Errorf("receipt of attempt %s: %w", r.AttemptID, err))
		}
	}
	return errors.Join(errs...)
}

func (s *Service) sweepAttempts(ctx context.Context) error {
	now := s.now()
	attempts, err := s.attempts.ClaimAttempts(ctx, now, now.Add(s.checkAfter), sweepBatch)
	errs := []error{err}
	for _, a := range attempts {
		if err := s.checkAttempt(ctx, a, now); err != nil {
			errs = append(errs, fmt.Errorf("check attempt %s: %w", a.ID, err))
		}
	}
	return errors.Join(errs...)
}

func (s *Service) checkAttempt(ctx context.Context, a store.Attempt, now time.Time) error {
	if a.Provider != s.provider.Name() {
		return fmt.Errorf("%w %q", ErrUnknownProvider, a.Provider)
	}
	callCtx, cancel := context.WithTimeout(ctx, providerCallTimeout)
	results, err := s.provider.Query(callCtx, a)
	cancel()
	if err != nil {
		return err
	}
	for _, res := range results {
		if !res.valid() || res.AttemptID != a.ID {
			return ErrInvalidCallback
		}
		received, err := s.applyProviderResult(ctx, res)
		if err != nil && !received {
			return err
		}
		if err != nil {
			s.logger.WarnContext(ctx, "provider money received, orders not updated yet", "attempt_id", a.ID, "err", err)
		}
	}
	if now.Before(a.ExpiresAt.Add(attemptCloseGrace)) {
		return nil
	}
	return s.attempts.CloseAttempt(ctx, a.ID, now)
}
