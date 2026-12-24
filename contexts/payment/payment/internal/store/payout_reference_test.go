package store_test

import (
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func TestPayoutLedgerReferencesAreStableAndDistinctPerSellerAndKey(t *testing.T) {
	requests := [][2]string{
		{"seller-a", "k-1"}, {"seller-b", "k-1"}, {"seller-a", "k-2"}, {"ab", "c"}, {"a", "bc"},
	}
	seen := map[string][2]string{store.PayoutReversalReference("p-1"): {"reversal", "p-1"}}
	for _, r := range requests {
		ref := store.PayoutDebitReference(r[0], r[1])
		if again := store.PayoutDebitReference(r[0], r[1]); again != ref {
			t.Errorf("%v: reference changed from %q to %q", r, ref, again)
		}
		if other, taken := seen[ref]; taken {
			t.Errorf("%v and %v share the reference %q", r, other, ref)
		}
		seen[ref] = r
	}
}

func TestPayoutLedgerReferencesNameTheirKindAndHideTheSeller(t *testing.T) {
	ref := store.PayoutDebitReference("seller-a", "k-1")
	if !strings.HasPrefix(ref, "payout:") {
		t.Errorf("debit reference %q has no payout: prefix", ref)
	}
	if strings.Contains(ref, "seller-a") || strings.Contains(ref, "k-1") {
		t.Errorf("debit reference %q shows the seller or the key", ref)
	}
	if got := store.PayoutReversalReference("p-1"); got != "payout-reject:p-1" {
		t.Errorf("reversal reference %q, want payout-reject:p-1", got)
	}
}
