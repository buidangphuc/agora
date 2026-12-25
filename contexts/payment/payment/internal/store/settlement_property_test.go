package store_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"testing"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

type settledSale struct {
	sale
	terms    store.Commissionable
	credited bool
	refunds  []store.Refund
}

type settlementRun struct {
	stores
	ctx   context.Context
	name  string
	sales []*settledSale
	calls []store.RefundRequest
}

func newSettlementRun(ctx context.Context, t *rapid.T, s stores, name string) *settlementRun {
	r := &settlementRun{stores: s, ctx: ctx, name: name}
	for i := range rapid.IntRange(1, 3).Draw(t, "sales") {
		x := &settledSale{}
		x.order, x.payment = fmt.Sprintf("%s-o%d", name, i), fmt.Sprintf("%s-p%d", name, i)
		x.seller = name + rapid.SampledFrom([]string{"-a", "-b"}).Draw(t, "seller")
		x.paid = vnd().Draw(t, "paid")
		if rapid.IntRange(0, 4).Draw(t, "breakdown") > 0 {
			x.share = rapid.OneOf(rapid.Just(int64(0)), vnd()).Draw(t, "share")
			x.terms = withBreakdown(rapid.Int64Range(0, x.paid+x.share).Draw(t, "base"), x.share, rapid.IntRange(0, 10000).Draw(t, "rate"))
			x.commission = nearestHalfUp(x.terms.Base, int64(x.terms.RateBps), 10000)
		}
		paySale(ctx, t, s, &x.sale)
		r.sales = append(r.sales, x)
	}
	return r
}

func (r *settlementRun) credit(t *rapid.T) {
	x := rapid.SampledFrom(r.sales).Draw(t, "sale")
	got, err := r.settle.CreditSettlement(r.ctx, x.order, x.seller, x.terms)
	if err != nil {
		t.Fatalf("credit %s: %v", x.order, err)
	}
	if got.Credited == x.credited {
		t.Fatalf("credit of %s reports credited=%v, credited before: %v", x.order, got.Credited, x.credited)
	}
	x.credited = true
}

func (r *settlementRun) refund(t *rapid.T) {
	x := rapid.SampledFrom(r.sales).Draw(t, "sale")
	left := x.paid - x.refunded
	req := store.RefundRequest{PaymentID: x.payment, Reason: "x", SourceID: fmt.Sprint(len(r.calls))}
	req.Requested = max(1, rapid.OneOf(
		rapid.Int64Range(1, 3), rapid.Int64Range(1, x.paid), rapid.Int64Range(max(1, left-1), left+1),
	).Draw(t, "requested"))
	req.Mode = rapid.SampledFrom([]store.RefundMode{store.RefundStrict, store.RefundClamp, store.RefundRemainder}).Draw(t, "mode")
	req.Source = map[store.RefundMode]string{
		store.RefundStrict: store.RefundSourceSellerOrAdmin, store.RefundClamp: store.RefundSourceReturn, store.RefundRemainder: store.RefundSourceOrderCancel,
	}[req.Mode]
	req.Key = r.name + "-r" + req.SourceID
	r.calls = append(r.calls, req)
	r.apply(t, req)
}

func (r *settlementRun) replay(t *rapid.T) {
	if len(r.calls) == 0 {
		return
	}
	req := rapid.SampledFrom(r.calls).Draw(t, "call")
	switch rapid.IntRange(0, 3).Draw(t, "change") {
	case 0:
		req.PaymentID = rapid.SampledFrom(r.sales).Draw(t, "sale").payment
	case 1:
		req.Requested++
	}
	r.apply(t, req)
}

func (r *settlementRun) expect(req store.RefundRequest) (x *settledSale, applied int64, writes bool, refusal error) {
	for _, s := range r.sales {
		if s.payment == req.PaymentID {
			x = s
		}
		for _, old := range s.refunds {
			if old.ID != req.Key {
				continue
			}
			if s.payment != req.PaymentID || (req.Mode != store.RefundRemainder && old.RequestedAmount != req.Requested) {
				return nil, 0, false, store.ErrRefundIDConflict
			}
			return s, old.Amount, false, nil
		}
	}
	left := x.paid - x.refunded
	switch {
	case req.Mode == store.RefundRemainder:
		return x, left, left > 0, nil
	case req.Mode == store.RefundClamp:
		return x, min(left, req.Requested), true, nil
	case left == 0:
		return nil, 0, false, store.ErrNotRefundable
	case req.Requested > left:
		return nil, 0, false, store.ErrExceedsRemainder
	}
	return x, req.Requested, true, nil
}

func (r *settlementRun) apply(t *rapid.T, req store.RefundRequest) {
	x, applied, writes, refusal := r.expect(req)
	got, err := r.settle.ApplyRefund(r.ctx, req)
	if !errors.Is(err, refusal) {
		t.Fatalf("refund %+v: %v, want %v", req, err, refusal)
	}
	if refusal != nil {
		return
	}
	if got.Created != writes || got.Refund.Amount != applied {
		t.Fatalf("refund %+v created=%v applied=%d, want %v and %d", req, got.Created, got.Refund.Amount, writes, applied)
	}
	if !writes {
		return
	}
	requested := req.Requested
	if req.Mode == store.RefundRemainder {
		requested = applied
	}
	x.refunds = append(x.refunds, store.Refund{ID: req.Key, RequestedAmount: requested, Amount: applied})
	x.refunded += applied
}

func (x *settledSale) booked() map[string]int64 {
	out := map[string]int64{}
	if !x.credited {
		return out
	}
	book := func(typ, ref string, amount int64) {
		if amount != 0 {
			out[typ+" "+ref] = amount
		}
	}
	book(store.LedgerTypeOrderSettlement, x.payment, x.paid+x.share)
	book(store.LedgerTypeCommission, x.payment, -x.commission)
	var refunded int64
	for _, r := range x.refunds {
		d0, r0, c0 := x.entries(refunded)
		refunded += r.Amount
		d1, r1, c1 := x.entries(refunded)
		book(store.LedgerTypeRefundDeduction, r.ID, d1-d0)
		book(store.LedgerTypeCommissionReversal, r.ID, r1-r0)
		book(store.LedgerTypePlatformVoucherClawback, r.ID, c1-c0)
	}
	return out
}

func (r *settlementRun) check(t *rapid.T) {
	want, balance := map[string]map[string]int64{}, map[string]int64{}
	for _, x := range r.sales {
		p, err := r.payments.GetTransaction(r.ctx, x.payment)
		if err != nil {
			t.Fatal(err)
		}
		status := store.PaymentStatusPaid
		switch {
		case x.refunded == x.paid:
			status = store.PaymentStatusRefunded
		case x.refunded > 0:
			status = store.PaymentStatusPartiallyRefunded
		}
		if p.RefundedAmount != x.refunded || p.Status != status {
			t.Fatalf("%s refunded %d of %d with status %d, want %d with %d", x.payment, p.RefundedAmount, p.Amount, p.Status, x.refunded, status)
		}
		if want[x.seller] == nil {
			want[x.seller] = map[string]int64{}
		}
		maps.Copy(want[x.seller], x.booked())
		if x.credited && x.refunded < x.paid {
			balance[x.seller] += x.net()
		}
	}
	for seller, entries := range want {
		if got := bookedFor(r.ctx, t, r.stores, seller); !maps.Equal(got, entries) {
			t.Fatalf("ledger of %s\n got %v\nwant %v", seller, got, entries)
		}
		got, err := r.ledger.Balance(r.ctx, seller)
		if err != nil {
			t.Fatal(err)
		}
		if got != balance[seller] {
			t.Fatalf("balance of %s is %d, want %d: a fully refunded order leaves nothing", seller, got, balance[seller])
		}
	}
}

func checkSettlementLedger(t *testing.T, open func() stores) {
	runs := 0
	rapid.Check(t, func(t *rapid.T) {
		runs++
		r := newSettlementRun(context.Background(), t, open(), fmt.Sprintf("s%d", runs))
		t.Repeat(map[string]func(*rapid.T){"credit": r.credit, "refund": r.refund, "replay": r.replay, "": r.check})
	})
}

func TestLedgerMatchesTheOrdersAfterAnyMixOfCreditsAndRefunds_Property(t *testing.T) {
	t.Run("memory", func(t *testing.T) {
		limitRapid(t, 500, 25)
		checkSettlementLedger(t, func() stores { return inMemoryStores(t) })
	})
	t.Run("postgres", func(t *testing.T) {
		limitRapid(t, 150, 15)
		s := postgresStores(t)
		checkSettlementLedger(t, func() stores { return s })
	})
}
