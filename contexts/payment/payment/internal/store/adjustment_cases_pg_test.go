package store_test

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestASaleForTheWrongSellerTakesTwoCorrections(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.seed(t, storetest.Sale("o1", "A", 475000))
		r.releaseOrder(t, "o1", "B")
		r.item(t, seen(entryRule, "o1"))

		right := r.booked(t, ofItem("k1", "B", entryRule, "o1", 475000, 0))
		wrong := r.booked(t, ofBatch("k2", "A", "sale:o1", -475000, 475000))

		if right.OrderID != "o1" || wrong.OrderID != "o1" {
			t.Errorf("orders = %q and %q", right.OrderID, wrong.OrderID)
		}
		if a, b := r.balance(t, "A"), r.balance(t, "B"); a != 0 || b != 475000 {
			t.Errorf("A has %d, B has %d", a, b)
		}
		if got := kinds(r.told()); !slices.Equal(got, []paymentv1.SellerBalanceChange{corrected, corrected}) {
			t.Errorf("told %v", got)
		}
	})
}

func TestACorrectionIsHeldWithItsOrder(t *testing.T) {
	r := postgresCorrections(t)
	r.seed(t, storetest.Sale("o1", "S", 5000))
	funds := func() store.Withdrawal {
		t.Helper()
		got, err := store.NewPostgresLedgerRepository(r.pool).SellerFunds(t.Context(), []string{"S"})
		if err != nil {
			t.Fatal(err)
		}
		return got["S"]
	}

	r.booked(t, ofBatch("k1", "S", "sale:o1", 1000, 5000))
	if got := funds(); got.Withdrawable != 0 || got.Held != 6000 {
		t.Errorf("before the release %+v", got)
	}
	released := store.NewPostgresSettlementLedger(r.pool, newOutbox(t, r.pool), nil, storetest.Money(r.pool))
	if err := released.ReleaseOrder(t.Context(), "o1", "S", time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := funds(); got.Withdrawable != 6000 || got.Held != 0 {
		t.Errorf("after the release %+v", got)
	}
}

func TestADebtWithoutARowIsRepaid(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.seed(t, took("u1", "S", "o1", 2000))
		r.refused(t, store.ErrAdjustmentAboveDebt, ofMoney("off", "S", writtenOff, 2001, -2000))
		if rows := r.debts(t, "S"); len(rows) != 0 {
			t.Errorf("a refusal left the row %+v", rows)
		}

		r.booked(t, ofMoney("part", "S", debtRepaid, 500, -2000))
		if rows := r.debts(t, "S"); len(rows) != 1 || rows[0].ClosedAt != nil || rows[0].CauseBatchID != "undo:u1" || rows[0].PeakAmount != 2000 {
			t.Errorf("rows = %+v", rows)
		}
		r.booked(t, ofMoney("rest", "S", debtRepaid, 1600, -1500))
		if rows := r.debts(t, "S"); len(rows) != 1 || rows[0].ClosedAt == nil || r.balance(t, "S") != 100 {
			t.Errorf("rows = %+v", rows)
		}
		if got := kinds(r.told()); !slices.Equal(got, []paymentv1.SellerBalanceChange{corrected, debtClosed}) {
			t.Errorf("told %v", got)
		}
	})
}

func TestEachReasonHasItsAccounts(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.seed(t, storetest.Sale("o1", "S", 475000))
		wrong := r.booked(t, ofBatch("k1", "S", "sale:o1", -495000, 475000))
		repaid := r.booked(t, ofMoney("k2", "S", debtRepaid, 5000, -20000))
		off := r.booked(t, ofMoney("k3", "S", writtenOff, 15000, -15000))

		for id, want := range map[string]map[books.Account]int64{
			wrong.ID:  {books.Seller: -495000, books.Adjustment: 495000},
			repaid.ID: {books.Seller: 5000, books.Bank: -5000},
			off.ID:    {books.Seller: 15000, books.Adjustment: -15000},
		} {
			got := map[books.Account]int64{}
			for _, l := range r.lines(t, "adjustment:"+id) {
				got[l.Account] += l.Amount
			}
			if !maps.Equal(got, want) {
				t.Errorf("lines = %v, want %v", got, want)
			}
		}
		rows := r.debts(t, "S")
		if wrong.OrderID != "o1" || r.balance(t, "S") != 0 || len(rows) != 1 {
			t.Fatalf("order %q, balance %d, debts %+v", wrong.OrderID, r.balance(t, "S"), rows)
		}
		if r.pool == nil {
			return
		}
		for id, want := range map[string][2]string{wrong.ID: {"sale:o1", ""}, repaid.ID: {"", rows[0].ID}, off.ID: {"", rows[0].ID}} {
			var batch, debt string
			if err := r.pool.QueryRow(t.Context(), `SELECT COALESCE(corrects_batch_id, ''), COALESCE(debt_id, '')
				FROM wallet_adjustments WHERE id = $1`, id).Scan(&batch, &debt); err != nil {
				t.Fatal(err)
			}
			if batch != want[0] || debt != want[1] {
				t.Errorf("row names batch %q and debt %q, want %v", batch, debt, want)
			}
		}
	})
}

func TestAWriteOffWaitsForThePayouts(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.release(t, "o1", "S", 475000)
		id := r.payout(t, "S", 475000)
		r.seed(t, took("u1", "S", "o1", 475000))

		r.refused(t, store.ErrAdjustmentPayoutOpen, ofMoney("pending", "S", writtenOff, 475000, -475000))
		r.payoutStatus(t, id, store.PayoutStatusProcessing)
		r.refused(t, store.ErrAdjustmentPayoutOpen, ofMoney("processing", "S", writtenOff, 475000, -475000))
		r.booked(t, ofMoney("repaid", "S", debtRepaid, 1000, -475000))

		if rows := r.debts(t, "S"); len(rows) != 1 || rows[0].ClosedAt != nil {
			t.Errorf("debts while the payout is open = %+v", rows)
		}
		r.payoutBack(t, id)
		if rows := r.debts(t, "S"); len(rows) != 1 || rows[0].ClosedAt == nil {
			t.Errorf("debts after the payout came back = %+v", rows)
		}
		r.refused(t, store.ErrAdjustmentAboveDebt, ofMoney("back", "S", writtenOff, 1, 1000))
	})
}

func TestARightDebitOfAnOpenPayoutIsNotGivenBack(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.release(t, "o1", "S", 1000000)
		right := r.payout(t, "S", 200000)
		r.refused(t, store.ErrAdjustmentPayoutOpen, ofBatch("pending", "S", "payout:"+right, 200000, 800000))
		r.payoutStatus(t, right, store.PayoutStatusProcessing)
		r.refused(t, store.ErrAdjustmentPayoutOpen, ofBatch("processing", "S", "payout:"+right, 1, 800000))
		r.booked(t, ofBatch("below-0", "S", "payout:"+right, -1000, 800000))

		pending, processing := r.payout(t, "S", 220000), r.payout(t, "S", 220000)
		r.payoutAmount(t, pending, 200000)
		r.payoutAmount(t, processing, 200000)
		r.payoutStatus(t, processing, store.PayoutStatusProcessing)
		r.booked(t, ofBatch("wrong-pending", "S", "payout:"+pending, 20000, 359000))
		r.booked(t, ofBatch("wrong-processing", "S", "payout:"+processing, 20000, 379000))
		if got := r.balance(t, "S"); got != 399000 {
			t.Errorf("balance = %d", got)
		}
	})
}

func TestAChangedBalanceStopsEveryReason(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.seed(t, took("u1", "S", "o1", 20000), storetest.Sale("o2", "S", 5000))

		r.refused(t, store.ErrAdjustmentBalanceChanged, ofBatch("wrong", "S", "sale:o2", -1, -20000))
		r.refused(t, store.ErrAdjustmentBalanceChanged, ofMoney("repaid", "S", debtRepaid, 1, -20000))
		r.refused(t, store.ErrAdjustmentBalanceChanged, ofMoney("off", "S", writtenOff, 15000, -20000))
		if rows, told := r.debts(t, "S"), r.told(); len(rows) != 0 || len(told) != 0 {
			t.Errorf("a refusal left %+v and told %+v", rows, told)
		}
		if _, total, err := r.ListAdjustments(t.Context(), "", store.ListPosition{}, 10); err != nil || total != 0 {
			t.Errorf("total = %d, %v", total, err)
		}

		first := r.booked(t, ofMoney("off", "S", writtenOff, 15000, -15000))
		if again := r.booked(t, ofMoney("off", "S", writtenOff, 15000, -15000)); !again.AlreadyBooked || again.ID != first.ID {
			t.Errorf("repeat = %+v", again)
		}
		r.booked(t, ofMoney("at-zero", "S", debtRepaid, 1, 0))
	})
}

func TestARepeatedWriteOffBooksNothing(t *testing.T) {
	r := postgresCorrections(t)
	r.seed(t, took("u1", "S", "o1", 20000))
	asked := ofMoney("k", "S", writtenOff, 20000, -20000)
	type answer struct {
		got store.AdjustmentResult
		err error
	}
	answers := make(chan answer, 8)
	for range 8 {
		go func() {
			got, err := r.CreateAdjustment(context.Background(), asked)
			answers <- answer{got, err}
		}()
	}
	ids, first := map[string]bool{}, 0
	for range 8 {
		a := <-answers
		if a.err != nil {
			t.Fatal(a.err)
		}
		ids[a.got.ID] = true
		if !a.got.AlreadyBooked {
			first++
		}
	}
	if late := r.booked(t, asked); !late.AlreadyBooked || !ids[late.ID] || len(ids) != 1 || first != 1 {
		t.Errorf("late %+v, ids %v, booked %d times", late, ids, first)
	}
	other := asked
	other.Amount = 1
	r.refused(t, store.ErrAdjustmentKeyTaken, other)
	if got := kinds(r.told()); !slices.Equal(got, []paymentv1.SellerBalanceChange{debtClosed}) || r.balance(t, "S") != 0 {
		t.Errorf("told %v, balance %d", got, r.balance(t, "S"))
	}
}
