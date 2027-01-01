package store_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	debtOpened    = paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_DEBT_OPENED
	debtClosed    = paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_DEBT_CLOSED
	corrected     = paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_CORRECTED
	released      = paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_ORDER_RELEASED
	byRefund      = paymentv1.SellerDebtCause_SELLER_DEBT_CAUSE_REFUND
	byCorrection  = paymentv1.SellerDebtCause_SELLER_DEBT_CAUSE_CORRECTION
	wrongBooking  = paymentv1.AdjustmentReason_ADJUSTMENT_REASON_WRONG_BOOKING
	noAdjustment  = paymentv1.AdjustmentReason_ADJUSTMENT_REASON_UNSPECIFIED
	noBalanceMove = paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_UNSPECIFIED
)

func TestTheTableOfADebt(t *testing.T) {
	now := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	opened := now.Add(-time.Hour)
	undo := books.Batch{
		ID: "undo:u", Kind: books.KindUndo, SellerID: "S", OrderID: "o1", ReferenceID: "u",
		Lines: []books.Line{{Account: books.Seller, Amount: -300}, {Account: books.BuyerMoney, Amount: 300}},
	}
	correction := books.CorrectionBatch(books.KindAdjustment, "adj", "S", "o2", -300)

	for _, balance := range []int64{100, 0, -100, -250} {
		for _, isOpen := range []bool{false, true} {
			for _, batch := range []books.Batch{undo, correction} {
				e := store.Entered{SellerID: "S", Batches: []books.Batch{batch}}
				cause := byRefund
				if batch.Kind == books.KindAdjustment {
					e.Reason, cause = wrongBooking, byCorrection
				}
				var open *store.SellerDebt
				if isOpen {
					open = &store.SellerDebt{ID: "d", SellerID: "S", Cause: byRefund, CauseBatchID: "old", OrderID: "o0", PeakAmount: 200, OpenedAt: opened}
				}
				row, change := store.NextDebt(open, balance, e, batch, now)

				want := noBalanceMove
				switch {
				case !isOpen && balance < 0:
					want = debtOpened
					if row == nil || row.ID == "" || row.SellerID != "S" || row.Cause != cause || row.CauseBatchID != batch.ID ||
						row.OrderID != batch.OrderID || row.PeakAmount != -balance || !row.OpenedAt.Equal(now) || row.ClosedAt != nil {
						t.Errorf("balance %d %s without a row: row = %+v", balance, batch.Kind, row)
						continue
					}
				case isOpen && balance < 0:
					if row == nil || row.ID != "d" || row.PeakAmount != max(200, -balance) || row.ClosedAt != nil {
						t.Errorf("balance %d %s with a row: row = %+v", balance, batch.Kind, row)
						continue
					}
				case isOpen:
					want = debtClosed
					if row == nil || row.ClosedAt == nil || !row.ClosedAt.Equal(now) || row.PeakAmount != 200 {
						t.Errorf("balance %d %s with a row: row = %+v", balance, batch.Kind, row)
						continue
					}
				default:
					if row != nil {
						t.Errorf("balance %d %s without a row: row = %+v", balance, batch.Kind, row)
					}
				}
				if want == noBalanceMove && e.Reason != noAdjustment {
					want = corrected
				}
				if want == noBalanceMove {
					if change != nil {
						t.Errorf("balance %d open %t %s: change = %+v, want none", balance, isOpen, batch.Kind, change)
					}
					continue
				}
				if change == nil || change.Change != want || change.SellerID != "S" || change.Reason != e.Reason || !change.At.Equal(now) {
					t.Errorf("balance %d open %t %s: change = %+v, want %v", balance, isOpen, batch.Kind, change, want)
					continue
				}
				expect := store.BalanceChange{SellerID: "S", Change: want, Reason: e.Reason, At: now}
				switch want {
				case debtOpened:
					expect.ID, expect.Amount, expect.OrderID, expect.DebtCause = row.ID, -balance, batch.OrderID, cause
				case debtClosed:
					expect.ID, expect.Amount, expect.OrderID, expect.DebtCause = "d", 200, "o0", byRefund
				case corrected:
					expect.ID, expect.Amount, expect.OrderID = "adj", -300, "o2"
				}
				if *change != expect {
					t.Errorf("balance %d open %t %s: change = %+v, want %+v", balance, isOpen, batch.Kind, *change, expect)
				}
				if isOpen && open.PeakAmount != 200 {
					t.Errorf("the rule changed the row it was given")
				}
			}
		}
	}
}
