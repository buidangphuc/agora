package fake

import (
	"context"
	"slices"
	"strings"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func (c *InMemoryCorrections) openItem(it Item) store.OpenItem {
	s := subjectOf(it)
	out := store.OpenItem{
		ReconciliationSubject: s, OrderID: store.OrderOfSubject(s), FirstSeen: it.FirstSeen,
		BookingMissing: c.bookingMissing(s), CompareAgain: true,
	}
	if a := it.Amount; a != nil {
		out.SellerID, out.OrderID, out.Amount = a.SellerID, a.OrderID, a.Amount
		out.CompareAgain = a.Ours != it.Ours || a.Theirs != it.Theirs || c.newer(a.SellerID, s, a.ComparedAt)
		out.AccountErased = c.settlement.ledger.money.erased[a.SellerID]
	}
	out.OtherItemFirst = s.Rule == store.RuleOrderZero && c.otherItemOpen(store.OrderOfSubject(s))
	return out
}

func (c *InMemoryCorrections) ListOpenItems(_ context.Context, f store.ItemFilter, after store.ListPosition, limit int) ([]store.OpenItem, int64, error) {
	defer c.lock()()
	rules := []string{store.RuleSettlementEntry, store.RuleCodShare, store.RuleUndoBatch, store.RuleOrderZero, store.RulePayoutEntry}
	var all []store.OpenItem
	for s, it := range c.items {
		seller := ""
		if it.Amount != nil {
			seller = it.Amount.SellerID
		}
		switch {
		case it.Resolved, !confirmed(it), !slices.Contains(rules, s.Rule), c.settled(it, seller),
			f.SellerID != "" && seller != f.SellerID,
			f.OrderID != "" && (s.Rule == store.RulePayoutEntry || store.OrderOfSubject(s) != f.OrderID):
			continue
		}
		all = append(all, c.openItem(it))
	}
	oldestFirst := func(a, b store.OpenItem) int {
		if d := a.FirstSeen.Compare(b.FirstSeen); d != 0 {
			return d
		}
		return strings.Compare(a.Rule+"/"+a.ID, b.Rule+"/"+b.ID)
	}
	slices.SortFunc(all, oldestFirst)
	total := int64(len(all))
	if !after.At.IsZero() {
		all = slices.DeleteFunc(all, func(it store.OpenItem) bool {
			if d := it.FirstSeen.Compare(after.At); d != 0 {
				return d < 0
			}
			return it.Rule+"/"+it.ID <= after.ID
		})
	}
	return all[:min(limit, len(all))], total, nil
}
