package payment

import (
	"context"
	"errors"
	"fmt"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

// withRefunds attaches the payment's refunds, oldest first (none without a settlement
// ledger).
func (s *Service) withRefunds(ctx context.Context, tx store.PaymentTransaction) (store.PaymentTransaction, error) {
	if s.settle == nil || tx.ID == "" {
		return tx, nil
	}
	refunds, err := s.settle.ListRefunds(ctx, tx.ID)
	if err != nil {
		return store.PaymentTransaction{}, fmt.Errorf("list refunds: %w", err)
	}
	tx.Refunds = refunds
	return tx, nil
}

// ValidRefundID reports whether id is a caller-chosen refund id: 1-64 characters of
// [A-Za-z0-9._:-] (payment-refund-model D2).
func ValidRefundID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, c := range []byte(id) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9',
			c == '.', c == '_', c == ':', c == '-':
		default:
			return false
		}
	}
	return true
}

// RefundPayment applies a seller or admin refund of amount in strict mode, keyed
// rpc:<refundID> (design D1/D2). A replay of the same id and amount returns the current
// state; ErrRefundIDConflict for the id on another payment or amount; ErrInvalidRefund
// when the payment is not PAID / PARTIALLY_REFUNDED; ErrExceedsRemainder above the
// remainder; ErrInvalidRefundID / ErrInvalidAmount for bad input. paymentID may be a
// transaction id or an order id.
func (s *Service) RefundPayment(
	ctx context.Context,
	paymentID string,
	refundID string,
	amount int64,
	reason string,
) (store.PaymentTransaction, bool, string, error) {
	if paymentID == "" {
		return store.PaymentTransaction{}, false, "", errors.New("payment id is required")
	}
	if !ValidRefundID(refundID) {
		return store.PaymentTransaction{}, false, "", ErrInvalidRefundID
	}
	if amount <= 0 {
		return store.PaymentTransaction{}, false, "", ErrInvalidAmount
	}

	tx, err := s.FindTransaction(ctx, paymentID)
	if err != nil {
		return store.PaymentTransaction{}, false, "", err
	}

	updated, err := s.refund(ctx, store.RefundRequest{
		PaymentID: tx.ID, Key: "rpc:" + refundID, Source: store.RefundSourceSellerOrAdmin,
		SourceID: refundID, Requested: amount, Reason: reason, Mode: store.RefundStrict,
	})
	if err != nil {
		return store.PaymentTransaction{}, false, "", err
	}
	return updated, true, "Hoàn tiền thành công", nil
}

// refund runs one ApplyRefund (design D1), maps its refusals and returns the payment
// with its refunds. Never blocked by the seller's balance or hold.
func (s *Service) refund(ctx context.Context, req store.RefundRequest) (store.PaymentTransaction, error) {
	res, err := s.applyRefund(ctx, req)
	if err != nil {
		return store.PaymentTransaction{}, err
	}
	return s.withRefunds(ctx, res.Transaction)
}

func (s *Service) applyRefund(ctx context.Context, req store.RefundRequest) (store.RefundResult, error) {
	if s.settle == nil {
		return store.RefundResult{}, ErrSettlementNotConfigured
	}
	res, err := s.settle.ApplyRefund(ctx, req)
	switch {
	case errors.Is(err, store.ErrNotRefundable):
		return store.RefundResult{}, ErrInvalidRefund
	case errors.Is(err, store.ErrExceedsRemainder), errors.Is(err, store.ErrRefundIDConflict),
		errors.Is(err, store.ErrTransactionNotFound), errors.Is(err, store.ErrInvalidAmount):
		return store.RefundResult{}, err
	case err != nil:
		return store.RefundResult{}, fmt.Errorf("refund payment: %w", err)
	}
	s.logger.InfoContext(ctx, "payment refund applied",
		"payment_id", req.PaymentID, "order_id", res.Transaction.OrderID,
		"refund_id", req.Key, "requested", res.Refund.RequestedAmount,
		"applied", res.Refund.Amount, "created", res.Created,
		"seller_deducted", res.Deducted)
	return res, nil
}
