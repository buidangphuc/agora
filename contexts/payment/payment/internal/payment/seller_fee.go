package payment

import (
	"context"
	"errors"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

// ChargeSellerFee debits a subscription fee from the seller's wallet, held money
// included, once per reference. A replay returns the stored batch id with created=false.
// It fails with ErrInsufficientBalance when the fee exceeds the balance and
// ErrFeeReferenceConflict when the reference was booked with another amount.
func (s *Service) ChargeSellerFee(ctx context.Context, sellerID string, amount int64, referenceID string) (string, bool, error) {
	if sellerID == "" {
		return "", false, errors.New("seller id is required")
	}
	if amount <= 0 {
		return "", false, store.ErrInvalidAmount
	}
	if referenceID == "" {
		return "", false, store.ErrReferenceRequired
	}
	if s.ledgerRepo == nil {
		return "", false, ErrLedgerNotConfigured
	}
	return s.ledgerRepo.ChargeFee(ctx, sellerID, amount, referenceID)
}
