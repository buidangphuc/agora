package store_test

import (
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
)

func aged(it fake.Item, age time.Duration) fake.Item {
	it.FirstSeen, it.LastSeen = time.Now().Add(-age), time.Now()
	return it
}

func openItems(t *testing.T, r correctionRig, f store.ItemFilter, after store.ListPosition, limit int) ([]store.OpenItem, []store.ReconciliationSubject, int64) {
	t.Helper()
	page, total, err := r.ListOpenItems(t.Context(), f, after, limit)
	if err != nil {
		t.Fatal(err)
	}
	var out []store.ReconciliationSubject
	for _, it := range page {
		out = append(out, it.ReconciliationSubject)
	}
	return page, out, total
}

func TestTheOpenItemsOldestFirstAndFiltered(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.seed(t, storetest.Sale("o1", "S", 100), storetest.Sale("o2", "T", 100))
		r.item(t, aged(comparedAt(seen(entryRule, "o1"), "S", 7, 0), 3*time.Hour))
		r.item(t, aged(comparedAt(seen(entryRule, "o2"), "T", 8, 0), 2*time.Hour))
		r.item(t, aged(comparedAt(seen(payoutRule, "o1"), "S", 9, 0), time.Hour))
		r.item(t, aged(seen("order_payment", "o1"), 4*time.Hour))
		young := seen(shareRule, "o1")
		young.LastSeen = young.FirstSeen.Add(time.Minute)
		r.item(t, young)
		done := seen(undoRule, "o1/u")
		done.Resolved = true
		r.item(t, done)

		page, got, total := openItems(t, r, store.ItemFilter{}, store.ListPosition{}, 2)
		if !slices.Equal(got, []store.ReconciliationSubject{subject(entryRule, "o1"), subject(entryRule, "o2")}) || total != 3 {
			t.Fatalf("first page = %+v of %d", got, total)
		}
		first := page[0]
		if first.SellerID != "S" || first.OrderID != "o1" || first.Amount != 7 || first.CompareAgain || first.BookingMissing ||
			first.AccountErased || first.OtherItemFirst {
			t.Errorf("first = %+v", first)
		}
		last := page[1]
		_, got, _ = openItems(t, r, store.ItemFilter{}, store.ListPosition{At: last.FirstSeen, ID: last.Rule + "/" + last.ID}, 2)
		if !slices.Equal(got, []store.ReconciliationSubject{subject(payoutRule, "o1")}) {
			t.Errorf("second page = %+v", got)
		}
		_, got, total = openItems(t, r, store.ItemFilter{SellerID: "S"}, store.ListPosition{}, 10)
		if !slices.Equal(got, []store.ReconciliationSubject{subject(entryRule, "o1"), subject(payoutRule, "o1")}) || total != 2 {
			t.Errorf("of S = %+v of %d", got, total)
		}
		_, got, _ = openItems(t, r, store.ItemFilter{OrderID: "o1"}, store.ListPosition{}, 10)
		if !slices.Equal(got, []store.ReconciliationSubject{subject(entryRule, "o1")}) {
			t.Errorf("of the order = %+v", got)
		}
	})
}

func TestWhatAnOpenItemSays(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.seed(t, storetest.Sale("o1", "S", 100))
		one := func(f store.ItemFilter, id store.ReconciliationSubject) store.OpenItem {
			t.Helper()
			page, _, _ := openItems(t, r, f, store.ListPosition{}, 20)
			for _, it := range page {
				if it.ReconciliationSubject == id {
					return it
				}
			}
			t.Fatalf("no item %+v in %+v", id, page)
			return store.OpenItem{}
		}

		r.item(t, aged(seen(entryRule, "o2"), time.Hour))
		bare := one(store.ItemFilter{OrderID: "o2"}, subject(entryRule, "o2"))
		if bare.SellerID != "" || bare.OrderID != "o2" || bare.Amount != 0 || !bare.CompareAgain || !bare.BookingMissing {
			t.Errorf("without an amount = %+v", bare)
		}
		if _, got, _ := openItems(t, r, store.ItemFilter{SellerID: "S"}, store.ListPosition{}, 20); len(got) != 0 {
			t.Errorf("of S = %+v", got)
		}

		stale := comparedAt(seen(entryRule, "o1"), "S", 5, -time.Hour)
		stale.Ours = "newer"
		r.item(t, aged(stale, time.Hour))
		if got := one(store.ItemFilter{SellerID: "S"}, subject(entryRule, "o1")); !got.CompareAgain || got.Amount != 5 || got.BookingMissing {
			t.Errorf("older texts = %+v", got)
		}

		r.item(t, aged(comparedAt(seen(zeroRule, "o1"), "S", 3, time.Hour), time.Hour))
		if got := one(store.ItemFilter{}, subject(zeroRule, "o1")); !got.OtherItemFirst || got.CompareAgain {
			t.Errorf("order_zero = %+v", got)
		}
		r.item(t, aged(comparedAt(seen(entryRule, "o1"), "S", 0, -time.Hour), time.Hour))
		if got := one(store.ItemFilter{}, subject(zeroRule, "o1")); got.OtherItemFirst {
			t.Errorf("beside an item that lacks nothing = %+v", got)
		}

		r.booked(t, ofBatch("k", "S", "sale:o1", -1, 100))
		if _, got, _ := openItems(t, r, store.ItemFilter{OrderID: "o1"}, store.ListPosition{}, 20); !slices.Equal(got, []store.ReconciliationSubject{subject(zeroRule, "o1")}) {
			t.Errorf("after the correction = %+v", got)
		}
		r.item(t, aged(comparedAt(seen(zeroRule, "o1"), "S", 3, -time.Hour), time.Hour))
		if got := one(store.ItemFilter{}, subject(zeroRule, "o1")); !got.CompareAgain {
			t.Errorf("corrected after the comparison = %+v", got)
		}
		r.erase(t, "S")
		if got := one(store.ItemFilter{}, subject(zeroRule, "o1")); !got.AccountErased {
			t.Errorf("erased = %+v", got)
		}
	})
}
