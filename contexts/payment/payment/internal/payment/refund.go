package payment

import (
	"context"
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
