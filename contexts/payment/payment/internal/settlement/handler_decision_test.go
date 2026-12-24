package settlement_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
)

func TestTheBreakdownCreditNeedsAllFourConsistentFields(t *testing.T) {
	const plainCredit = "credit o1 s1 1000"
	cases := map[string]struct {
		fields breakdown
		call   string
	}{
		"items absent":    {breakdown{shipping: amt(30), shop: amt(20), platform: amt(10)}, plainCredit},
		"shipping absent": {breakdown{items: amt(100), shop: amt(20), platform: amt(10)}, plainCredit},
		"shop absent":     {breakdown{items: amt(100), shipping: amt(30), platform: amt(10)}, plainCredit},
		"platform absent": {breakdown{items: amt(100), shipping: amt(30), shop: amt(20)}, plainCredit},
		"all present": {
			breakdown{items: amt(100), shipping: amt(30), shop: amt(20), platform: amt(10)},
			"breakdown o1 s1 1000 items=100 shipping=30 shop=20 platform=10",
		},
		"zero is a present value": {
			breakdown{items: amt(100), shipping: amt(0), shop: amt(0), platform: amt(0)},
			"breakdown o1 s1 1000 items=100 shipping=0 shop=0 platform=0",
		},
		"shop discount equal to the subtotal": {
			breakdown{items: amt(100), shipping: amt(0), shop: amt(100), platform: amt(0)},
			"breakdown o1 s1 1000 items=100 shipping=0 shop=100 platform=0",
		},
		"shop discount above the subtotal": {fields: breakdown{items: amt(100), shipping: amt(0), shop: amt(101), platform: amt(0)}},
		"negative shop discount":           {fields: breakdown{items: amt(100), shipping: amt(0), shop: amt(-1), platform: amt(0)}},
		"negative items":                   {fields: breakdown{items: amt(-1), shipping: amt(0), shop: amt(0), platform: amt(0)}},
		"negative shipping":                {fields: breakdown{items: amt(100), shipping: amt(-1), shop: amt(0), platform: amt(0)}},
		"negative platform discount":       {fields: breakdown{items: amt(100), shipping: amt(0), shop: amt(0), platform: amt(-1)}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			a := &scriptedApplier{}
			record := toRecord(paidBreakdownRecord(t, "o1", 1000, tc.fields, "s1"))
			err := settlement.NewHandler(a, quiet).Handle(context.Background(), record)
			if tc.call == "" {
				wantCalls(t, a)
				if !isPermanent(err) {
					t.Fatalf("error %v, want a permanent one", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			wantCalls(t, a, tc.call)
		})
	}
}
