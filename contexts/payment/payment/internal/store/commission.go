package store

import (
	"math"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
)

type Commissionable struct {
	PlatformDiscount int64
	Base             int64
	RateBps          int
	OK               bool
}

const (
	LedgerTypeCommission         = "COMMISSION"
	LedgerTypeCommissionReversal = "COMMISSION_REVERSAL"
)

func (t PaymentTransaction) Closes(r Refund) bool {
	return t.Value() == 0 && r.Source == RefundSourceOrderCancel
}

func (c Commissionable) creditAmount(paid int64) int64 {
	if !c.OK {
		return paid
	}
	return paid + c.PlatformDiscount
}

func (c Commissionable) commission() (amount int64, rateBps int) {
	if !c.OK {
		return 0, 0
	}
	return books.CommissionAmount(c.Base, int64(c.RateBps)), c.RateBps
}

func (c Commissionable) CreditAmount(paid int64) int64 { return c.creditAmount(paid) }

func (c Commissionable) CommissionEntry(sellerID, paymentID string) (LedgerEntry, bool) {
	amount, rate := c.commission()
	if amount <= 0 || rate < 0 || rate > math.MaxInt32 {
		return LedgerEntry{}, false
	}
	return LedgerEntry{
		SellerID:    sellerID,
		Type:        LedgerTypeCommission,
		Amount:      -amount,
		Status:      LedgerStatusCompleted,
		ReferenceID: paymentID,
		RateBps:     int32(rate),
	}, true
}

func ReversalEntry(sellerID, refundKey string, amount int64) LedgerEntry {
	return LedgerEntry{
		SellerID:    sellerID,
		Type:        LedgerTypeCommissionReversal,
		Amount:      amount,
		Status:      LedgerStatusCompleted,
		ReferenceID: refundKey,
	}
}
