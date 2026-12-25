package store_test

import (
	"errors"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func heldAt(credits []store.HeldCredit, h store.Holdback) (inside []store.HeldCredit, held int64) {
	for _, c := range credits {
		if h.Now.Sub(c.CreatedAt) < h.Window {
			inside = append(inside, c)
			held += max(c.Net, 0)
		}
	}
	return inside, held
}

func TestAHeldPayoutPassesAtTheNamedInstantAndNotBefore(t *testing.T) {
	limitRapid(t, 5000, 30)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	rapid.Check(t, func(t *rapid.T) {
		hours := rapid.IntRange(1, 20).Draw(t, "window hours")
		credits := rapid.SliceOfN(rapid.Custom(func(t *rapid.T) store.HeldCredit {
			age := rapid.IntRange(0, hours-1).Draw(t, "age hours")
			return store.HeldCredit{
				CreatedAt: now.Add(-time.Duration(age) * time.Hour),
				Net:       rapid.Int64Range(-50, 100).Draw(t, "net"),
			}
		}), 0, 6).Draw(t, "credits")
		balance := rapid.Int64Range(-50, 600).Draw(t, "balance")
		amount := rapid.Int64Range(1, 600).Draw(t, "amount")

		check := func(at time.Time) (int64, error) {
			h := store.Holdback{Window: time.Duration(hours) * time.Hour, Now: at}
			inside, held := heldAt(credits, h)
			return held, store.CheckWithdrawable(balance, amount, inside, h)
		}
		held, err := check(now)
		var onHold *store.FundsOnHoldError
		switch {
		case amount > balance:
			if !errors.Is(err, store.ErrInsufficientBalance) {
				t.Fatalf("payout of %d from a balance of %d: %v, want ErrInsufficientBalance", amount, balance, err)
			}
		case amount <= balance-held:
			if err != nil {
				t.Fatalf("payout of %d from a balance of %d with %d held: %v, want it accepted", amount, balance, held, err)
			}
		case !errors.As(err, &onHold):
			t.Fatalf("payout of %d from a balance of %d with %d held: %v, want a FundsOnHoldError", amount, balance, held, err)
		default:
			if _, err := check(onHold.Until); err != nil {
				t.Fatalf("the same payout at the named instant %s: %v, want it accepted", onHold.Until, err)
			}
			if _, err := check(onHold.Until.Add(-time.Nanosecond)); !errors.Is(err, store.ErrFundsOnHold) {
				t.Fatalf("the same payout just before %s: %v, want it held", onHold.Until, err)
			}
		}
	})
}
