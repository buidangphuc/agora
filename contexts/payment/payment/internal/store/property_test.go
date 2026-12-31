package store_test

import (
	"context"
	"flag"
	"math/big"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func limitRapid(t *testing.T, checks, steps int) {
	t.Helper()
	for name, value := range map[string]int{"rapid.checks": checks, "rapid.steps": steps} {
		old := flag.Lookup(name).Value.String()
		if err := flag.Set(name, strconv.Itoa(value)); err != nil {
			t.Fatalf("set %s: %v", name, err)
		}
		t.Cleanup(func() { _ = flag.Set(name, old) })
	}
}

func nearestHalfUp(a, b, c int64) int64 {
	exact := new(big.Rat).SetFrac(new(big.Int).Mul(big.NewInt(a), big.NewInt(b)), big.NewInt(c))
	n, _ := new(big.Int).SetString(exact.FloatString(0), 10)
	return n.Int64()
}

type sale struct {
	seller, order, payment string

	paid, share, commission int64
	refunded                int64
}

func (s *sale) entries(refunded int64) (deduction, reversal, clawback int64) {
	return -refunded, floorShare(s.commission, refunded, s.paid), -floorShare(s.share, refunded, s.paid)
}

func (s *sale) net() int64 {
	deduction, reversal, clawback := s.entries(s.refunded)
	return s.paid + s.share - s.commission + deduction + reversal + clawback
}

func vnd() *rapid.Generator[int64] {
	return rapid.OneOf(rapid.Int64Range(1, 30), rapid.Int64Range(1, 5_000_000), rapid.Int64Range(1, 1_000_000_000_000_000))
}

func paySale(ctx context.Context, t *rapid.T, s stores, x *sale) {
	if _, err := s.payments.CreateTransaction(ctx, store.PaymentTransaction{ID: x.payment, OrderID: x.order, BuyerID: "buyer", Amount: x.paid}); err != nil {
		t.Fatalf("create %s: %v", x.payment, err)
	}
	if _, err := s.payments.UpdateTransactionStatus(ctx, x.payment, store.PaymentStatusPaid, "MOCK-REF"); err != nil {
		t.Fatalf("pay %s: %v", x.payment, err)
	}
	tx, err := s.payments.GetTransaction(ctx, x.payment)
	if err != nil {
		t.Fatalf("get %s: %v", x.payment, err)
	}
	if err := s.receive(tx); err != nil {
		t.Fatalf("receipt %s: %v", x.payment, err)
	}
}

func bookedFor(ctx context.Context, t *rapid.T, s stores, seller string) map[string]int64 {
	entries, _, err := s.ledger.ListEntries(ctx, seller, 0, 10000)
	if err != nil {
		t.Fatalf("list %s: %v", seller, err)
	}
	out := map[string]int64{}
	for _, e := range entries {
		key := e.Type + " " + e.ReferenceID
		if strings.Contains(e.ID, ":back/") {
			key += ":back"
		}
		if _, twice := out[key]; twice {
			t.Fatalf("%s is booked twice", key)
		}
		out[key] = e.Amount
	}
	return out
}
