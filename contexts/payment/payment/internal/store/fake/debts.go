package fake

import (
	"context"
	"slices"
	"strings"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func (c *InMemoryCorrections) ListOpenDebts(ctx context.Context, after store.ListPosition, limit int) ([]store.OpenDebt, int64, error) {
	defer c.lock()()
	money := c.settlement.ledger.money
	oldestFirst := func(a, b store.SellerDebt) int {
		if d := a.OpenedAt.Compare(b.OpenedAt); d != 0 {
			return d
		}
		return strings.Compare(a.ID, b.ID)
	}
	open := slices.DeleteFunc(slices.Clone(money.debts), func(d store.SellerDebt) bool { return d.ClosedAt != nil })
	slices.SortFunc(open, oldestFirst)
	total := int64(len(open))
	open = slices.DeleteFunc(open, func(d store.SellerDebt) bool {
		return oldestFirst(d, store.SellerDebt{ID: after.ID, OpenedAt: after.At}) <= 0
	})
	var out []store.OpenDebt
	for _, d := range open {
		if len(out) == limit {
			break
		}
		owed, ok := store.OwedBy(ctx, d, money.balanceOf(d.SellerID))
		if !ok {
			continue
		}
		row := store.OpenDebt{SellerDebt: d, Amount: owed}
		for _, p := range c.wallet.payouts {
			if p.SellerID == d.SellerID && (p.Status == store.PayoutStatusPending || p.Status == store.PayoutStatusProcessing) {
				row.OpenPayouts += p.Amount
			}
		}
		out = append(out, row)
	}
	return out, total, nil
}

func (c *InMemoryCorrections) OpenDebtOf(_ context.Context, sellerID string) (store.SellerDebt, bool, error) {
	defer c.lock()()
	money := c.settlement.ledger.money
	if at := money.openAt(sellerID); at >= 0 {
		return money.debts[at], true, nil
	}
	return store.SellerDebt{}, false, nil
}
