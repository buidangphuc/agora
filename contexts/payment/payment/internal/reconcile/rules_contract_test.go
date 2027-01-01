package reconcile_test

import (
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/reconcile"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

func TestEveryRuleOfTheContractExists(t *testing.T) {
	values := paymentv1.ReconciliationRule(0).Descriptor().Values()
	if values.Len() < 2 {
		t.Fatalf("the contract has %d rules", values.Len())
	}
	for i := range values.Len() {
		rule := paymentv1.ReconciliationRule(values.Get(i).Number())
		if rule == paymentv1.ReconciliationRule_RECONCILIATION_RULE_UNSPECIFIED {
			continue
		}
		if word := enumtext.Of(rule); !slices.Contains(reconcile.Rules, word) {
			t.Errorf("the rule %s of the contract is no rule of the comparison: %q", rule, word)
		}
	}
}
