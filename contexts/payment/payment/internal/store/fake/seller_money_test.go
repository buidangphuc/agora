package fake

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func TestTheTwinForgetsAFailedRun(t *testing.T) {
	l := NewInMemoryLedgerRepository()
	take := func(id, sellerID string, amount int64) {
		t.Helper()
		b := books.Batch{
			ID: "undo:" + id, Kind: books.KindUndo, SellerID: sellerID, OrderID: "o", ReferenceID: id,
			Lines: []books.Line{{Account: books.Seller, Amount: -amount}, {Account: books.BuyerMoney, Amount: amount}},
		}
		if _, err := l.Book(b); err != nil {
			t.Fatal(err)
		}
		if err := l.AfterEntries(store.Entered{SellerID: sellerID, Batches: []books.Batch{b}}); err != nil {
			t.Fatal(err)
		}
	}
	take("u1", "S", 100)

	restore := l.money.save()
	take("u2", "S", 200)
	take("u3", "T", 50)
	l.Erase("E")
	l.TellPayout(store.PayoutRequest{ID: "p", SellerID: "S"})
	l.TellUnmatched(store.UnmatchedChange{ID: "r", BuyerID: "B"})
	restore()

	if debts := l.Debts("S"); len(debts) != 1 || debts[0].PeakAmount != 100 {
		t.Errorf("debts of S = %+v", debts)
	}
	if debts := l.Debts("T"); len(debts) != 0 {
		t.Errorf("debts of T = %+v", debts)
	}
	payouts, balances, loose := l.Changes()
	if len(payouts) != 0 || len(balances) != 1 || len(loose) != 0 || l.money.erased["E"] {
		t.Errorf("payouts %+v balances %+v loose %+v", payouts, balances, loose)
	}
}

func TestTheTwinKeepsTheFirstRelease(t *testing.T) {
	l := NewInMemoryLedgerRepository()
	settle := &InMemorySettlementLedger{ledger: l}
	first := time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)
	for _, again := range []struct {
		sellerID string
		at       time.Time
	}{{"S", first}, {"T", first.Add(time.Hour)}} {
		if err := settle.ReleaseOrder(context.Background(), "o", again.sellerID, again.at); err != nil {
			t.Fatal(err)
		}
	}
	if got := l.books.released["o"]; got != (release{SellerID: "S", At: first}) {
		t.Errorf("release = %+v", got)
	}

	sale, _ := books.Sale{OrderID: "o", SellerID: "T", Money: 100}.Batch()
	if _, err := l.Book(sale); err != nil {
		t.Fatal(err)
	}
	if err := l.AfterEntries(store.Entered{SellerID: "T", Batches: []books.Batch{sale}}); err != nil {
		t.Fatal(err)
	}
	if _, balances, _ := l.Changes(); len(balances) != 0 {
		t.Errorf("a release of another seller told %+v", balances)
	}
}
