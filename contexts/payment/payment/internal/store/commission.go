package store

import (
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
