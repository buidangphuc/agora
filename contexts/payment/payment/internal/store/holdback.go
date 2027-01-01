package store

import (
	"errors"
	"time"
)

var ErrFundsOnHold = errors.New("amount is held while its orders can be returned")

type Withdrawal struct {
	Balance        int64
	Held           int64
	Withdrawable   int64
	Fees           int64
	HeldForRulings int64
}

type PayoutRef struct {
	SellerID    string
	RequestedAt time.Time
}

func (w Withdrawal) Short() bool { return w.Balance+w.Fees < w.Held }

func (w Withdrawal) HeldOfBalance() int64 { return min(w.Held, max(w.Balance, 0)) }

func (w Withdrawal) HeldForRulingsOfBalance() int64 { return min(w.HeldForRulings, w.HeldOfBalance()) }

func CheckWithdrawable(w Withdrawal, amount int64) error {
	if w.Balance < amount {
		return ErrInsufficientBalance
	}
	if w.Withdrawable < amount {
		return ErrFundsOnHold
	}
	return nil
}
