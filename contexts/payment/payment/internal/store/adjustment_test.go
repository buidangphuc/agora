package store_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestEveryKindOfBatchExplainsItsItem(t *testing.T) {
	for kind, want := range map[books.Kind]store.ReconciliationSubject{
		books.KindSale:             subject(entryRule, "o"),
		books.KindCodSale:          subject(shareRule, "o"),
		books.KindUndo:             subject(undoRule, "o/r"),
		books.KindCodUndo:          subject(undoRule, "o/r"),
		books.KindCompensation:     subject(undoRule, "o/r"),
		books.KindCompensationCash: subject(undoRule, "o/r"),
		books.KindCompensationBack: subject(undoRule, "o/r"),
		books.KindPayout:           subject(payoutRule, "r"),
		books.KindPayoutBack:       subject(payoutRule, "r"),
		books.KindPayoutUnclaimed:  subject(payoutRule, "r"),
		books.KindFee:              {},
		books.KindAdjustment:       {},
		books.KindRepayment:        {},
		books.KindWriteOff:         {},
	} {
		got, ok := store.ExplainedBy(books.Batch{Kind: kind, OrderID: "o", ReferenceID: "r"})
		if got != want || ok != (want != store.ReconciliationSubject{}) {
			t.Errorf("%s explains %+v, %t", kind, got, ok)
		}
	}
}

func TestTheOrderOfASubjectAndTheLimitOfADebt(t *testing.T) {
	for in, want := range map[store.ReconciliationSubject]string{
		subject(entryRule, "o"): "o", subject(undoRule, "o/return:r"): "o", subject(zeroRule, "o"): "o", subject(payoutRule, "p"): "",
	} {
		if got := store.OrderOfSubject(in); got != want {
			t.Errorf("order of %+v = %q", in, got)
		}
	}
	for _, c := range []struct {
		balance, amount int64
		want            bool
	}{{-300, 300, true}, {-300, 301, false}, {0, 1, false}, {10, 1, false}} {
		if got := store.WithinDebt(c.balance, c.amount); got != c.want {
			t.Errorf("WithinDebt(%d, %d) = %t", c.balance, c.amount, got)
		}
	}
}

func TestEveryReasonHasItsKind(t *testing.T) {
	for reason, want := range map[paymentv1.AdjustmentReason]books.Kind{
		wrongBooking: books.KindAdjustment, debtRepaid: books.KindRepayment, writtenOff: books.KindWriteOff,
	} {
		if got := store.KindOfReason(reason); got != want {
			t.Errorf("%s = %s", reason, got)
		}
	}
}

func TestTheSameRequest(t *testing.T) {
	stored := store.Adjustment{SellerID: "S", Amount: -1, Reason: wrongBooking, CorrectsBatchID: "sale:o"}
	line, further := subject(entryRule, "o"), subject(undoRule, "o/u")
	asked := store.AdjustmentAsked{SellerID: "S", Amount: -1, Reason: wrongBooking, CorrectsBatchID: "sale:o"}
	with := func(also ...store.ReconciliationSubject) store.AdjustmentAsked {
		in := asked
		in.AlsoSettles = also
		return in
	}
	for name, c := range map[string]struct {
		items []store.ReconciliationSubject
		in    store.AdjustmentAsked
		want  bool
	}{
		"nothing stored":                  {nil, asked, true},
		"the explained item is dropped":   {[]store.ReconciliationSubject{line}, asked, true},
		"and on the asked side":           {nil, with(line), true},
		"in any order":                    {[]store.ReconciliationSubject{line, further}, with(further, line), true},
		"a further item more":             {nil, with(further), false},
		"a further item less":             {[]store.ReconciliationSubject{further}, asked, false},
		"another amount":                  {nil, store.AdjustmentAsked{SellerID: "S", Amount: -2, Reason: wrongBooking, CorrectsBatchID: "sale:o"}, false},
		"another balance is not compared": {nil, store.AdjustmentAsked{SellerID: "S", Amount: -1, Reason: wrongBooking, CorrectsBatchID: "sale:o", ExpectedBalance: 9}, true},
	} {
		if got := store.SameRequest(stored, c.items, c.in, line); got != c.want {
			t.Errorf("%s = %t", name, got)
		}
	}
}

const (
	debtRepaid = paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_REPAID
	writtenOff = paymentv1.AdjustmentReason_ADJUSTMENT_REASON_DEBT_WRITTEN_OFF
)
