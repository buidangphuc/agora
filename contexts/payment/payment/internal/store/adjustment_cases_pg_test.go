package store_test

import (
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestASaleForTheWrongSellerTakesTwoCorrections(t *testing.T) {
	r := postgresCorrections(t)
	r.seed(t, storetest.Sale("o1", "A", 475000))
	released := store.NewPostgresSettlementLedger(r.pool, newOutbox(t, r.pool), nil, storetest.Money(r.pool))
	if err := released.ReleaseOrder(t.Context(), "o1", "B", time.Now()); err != nil {
		t.Fatal(err)
	}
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
