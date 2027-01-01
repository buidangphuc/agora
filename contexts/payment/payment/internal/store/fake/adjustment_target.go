package fake

import (
	"slices"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/reconcile"
)

type memoryTarget struct {
	orderID string
	settles []Item
}

func subjectOf(it Item) store.ReconciliationSubject {
	return store.ReconciliationSubject{Rule: it.Rule, ID: it.ID}
}

func sameTexts(a, b Item) bool { return a.Ours == b.Ours && a.Theirs == b.Theirs }

// settled says that a correction, of sellerID unless that is empty, has stored it with its present texts.
func (c *InMemoryCorrections) settled(it Item, sellerID string) bool {
	return slices.ContainsFunc(c.adjustments, func(a memoryAdjustment) bool {
		return (sellerID == "" || a.SellerID == sellerID) &&
			slices.ContainsFunc(a.texts, func(s Item) bool { return subjectOf(s) == subjectOf(it) && sameTexts(s, it) })
	})
}

func (c *InMemoryCorrections) owns(sellerID string, s store.ReconciliationSubject) bool {
	if s.Rule == store.RulePayoutEntry {
		return c.wallet.payouts[s.ID].SellerID == sellerID
	}
	order := store.OrderOfSubject(s)
	m := c.settlement.ledger.books
	if m.released[order].SellerID == sellerID || c.settlement.cashSales[order].SellerID == sellerID {
		return true
	}
	for _, r := range c.settlement.undos {
		if r.Undo.OrderID == order && r.Undo.SellerID == sellerID {
			return true
		}
	}
	return slices.ContainsFunc(m.ofOrder(order), func(b books.Batch) bool { return b.SellerID == sellerID })
}

func (c *InMemoryCorrections) bookingMissing(s store.ReconciliationSubject) bool {
	order := store.OrderOfSubject(s)
	switch s.Rule {
	case store.RuleSettlementEntry:
		_, found := c.settlement.ledger.books.batches["sale:"+order]
		return !found
	case store.RuleCodShare:
		_, found := c.settlement.cashSales[order]
		return !found
	case store.RuleUndoBatch:
		_, id, _ := strings.Cut(s.ID, "/")
		r, found := c.settlement.undos[id]
		return !found || r.Undo.OrderID != order || !r.Booked()
	}
	return false
}

func (c *InMemoryCorrections) ofPayout(a memoryAdjustment, payoutID string) bool {
	item := store.ReconciliationSubject{Rule: store.RulePayoutEntry, ID: payoutID}
	if a.Item == item || slices.Contains(a.items, item) {
		return true
	}
	if id, ok := strings.CutPrefix(a.CorrectsBatchID, "adjustment:"); ok {
		return slices.ContainsFunc(c.adjustments, func(p memoryAdjustment) bool { return p.ID == id && c.ofPayout(p, payoutID) })
	}
	return a.CorrectsBatchID == books.PayoutBatch(payoutID, "", 0).ID || a.CorrectsBatchID == books.PayoutBackBatch(payoutID, "", 0).ID
}

func (c *InMemoryCorrections) newer(sellerID string, s store.ReconciliationSubject, since time.Time) bool {
	return slices.ContainsFunc(c.adjustments, func(a memoryAdjustment) bool {
		if a.SellerID != sellerID || !a.CreatedAt.After(since) {
			return false
		}
		if s.Rule == store.RulePayoutEntry {
			return c.ofPayout(a, s.ID)
		}
		return a.OrderID == store.OrderOfSubject(s)
	})
}

func (c *InMemoryCorrections) otherItemOpen(orderID string) bool {
	for s, it := range c.items {
		if !slices.Contains([]string{store.RuleSettlementEntry, store.RuleCodShare, store.RuleUndoBatch}, s.Rule) ||
			it.Resolved || store.OrderOfSubject(s) != orderID || c.settled(it, "") {
			continue
		}
		if a := it.Amount; a != nil && a.Ours == it.Ours && a.Theirs == it.Theirs && a.Amount == 0 {
			continue
		}
		return true
	}
	return false
}

func confirmed(it Item) bool { return !it.LastSeen.Before(it.FirstSeen.Add(reconcile.ConfirmAfter)) }

func (c *InMemoryCorrections) checkItem(sellerID string, s store.ReconciliationSubject, orderID string, target bool) (Item, error) {
	it, found := c.items[s]
	if !found || it.Resolved || !confirmed(it) || store.OrderOfSubject(s) != orderID || !c.owns(sellerID, s) {
		return Item{}, store.ErrAdjustmentTarget
	}
	since := it.LastSeen
	if it.Amount != nil {
		since = it.Amount.ComparedAt
	}
	switch {
	case c.settled(it, sellerID), target && c.newer(sellerID, s, since):
		return Item{}, store.ErrAdjustmentAlreadyMade
	case target && s.Rule == store.RuleOrderZero && c.otherItemOpen(orderID):
		return Item{}, store.ErrAdjustmentOtherItemOpen
	case c.bookingMissing(s):
		return Item{}, store.ErrAdjustmentBookingMissing
	}
	return it, nil
}

func (c *InMemoryCorrections) rightDebitOfOpenPayout(b books.Batch) bool {
	p, found := c.wallet.payouts[b.ReferenceID]
	return found && b.Kind == books.KindPayout && (p.Status == store.PayoutStatusPending || p.Status == store.PayoutStatusProcessing) &&
		b.SameContent(books.PayoutBatch(p.ID, p.SellerID, p.Amount))
}

func (c *InMemoryCorrections) targetOf(in store.AdjustmentAsked) (memoryTarget, error) {
	var out memoryTarget
	var explained store.ReconciliationSubject
	var explains bool
	if in.CorrectsBatchID == "" {
		out.orderID = store.OrderOfSubject(in.Item)
		it, err := c.checkItem(in.SellerID, in.Item, out.orderID, true)
		if err != nil {
			return out, err
		}
		if in.Item.Rule != store.RuleOrderZero {
			out.settles = append(out.settles, it)
		}
	} else {
		b, found := c.settlement.ledger.books.batches[in.CorrectsBatchID]
		if !found || b.SellerID != in.SellerID || !slices.ContainsFunc(b.Lines, func(l books.Line) bool { return l.Account == books.Seller }) {
			return out, store.ErrAdjustmentTarget
		}
		if in.Amount > 0 && c.rightDebitOfOpenPayout(b) {
			return out, store.ErrAdjustmentPayoutOpen
		}
		out.orderID = b.OrderID
		explained, explains = store.ExplainedBy(b)
		if slices.ContainsFunc(c.adjustments, func(a memoryAdjustment) bool {
			return a.SellerID == in.SellerID && (a.CorrectsBatchID == b.ID || slices.Contains(a.items, explained))
		}) {
			return out, store.ErrAdjustmentAlreadyMade
		}
	}
	for _, s := range in.AlsoSettles {
		it, err := c.checkItem(in.SellerID, s, out.orderID, false)
		if err != nil {
			return out, err
		}
		out.settles = append(out.settles, it)
	}
	if explains && !slices.Contains(in.AlsoSettles, explained) {
		if it, found := c.items[explained]; found && !it.Resolved && !c.bookingMissing(explained) {
			out.settles = append(out.settles, it)
		}
	}
	return out, nil
}
