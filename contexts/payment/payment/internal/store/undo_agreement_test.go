package store_test

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"
)

type agreementSeries struct {
	value, items, platform int64
	xu                     int64
	refunds                []store.RefundRequest
	creditAt               int
}

func randomSeries(seed uint64) agreementSeries {
	rng := rand.New(rand.NewPCG(seed, 11))
	upTo := func(n int64) int64 {
		if n <= 0 {
			return 0
		}
		return rng.Int64N(n + 1)
	}
	items, shipping := 1+rng.Int64N(500000), upTo(50000)
	platform := upTo(items)
	value := items + shipping - platform
	if value == 0 {
		value, shipping = 1, shipping+1
	}
	goodsPaid := value - min(shipping, value)
	out := agreementSeries{value: value, items: items, platform: platform, xu: upTo(value)}
	var goodsDone, valueDone int64
	voucherAt := func(done int64) int64 {
		if goodsPaid == 0 {
			return 0
		}
		return undocalc.Share(platform, done, goodsPaid)
	}
	sums := func(all bool) *store.UndoSums {
		return &store.UndoSums{GoodsPaid: goodsPaid, GoodsUndone: goodsDone, VoucherUndone: voucherAt(goodsDone), AllGoods: all, ValueUndone: valueDone}
	}
	for i := range rng.IntN(6) {
		id := fmt.Sprint(i)
		if rng.IntN(3) == 0 {
			amount := 1 + upTo(value/2)
			if rng.IntN(2) == 0 {
				goodsDone += min(amount, goodsPaid-goodsDone)
				valueDone += amount
			}
			out.refunds = append(out.refunds, store.RefundRequest{
				Key: "rpc:" + id, Source: store.RefundSourceSellerOrAdmin, SourceID: id, Requested: amount, Mode: store.RefundStrict,
			})
			continue
		}
		part := upTo(goodsPaid - goodsDone)
		goodsDone += part
		valueDone += part
		out.refunds = append(out.refunds, store.RefundRequest{
			Key: "return:" + id, Source: store.RefundSourceReturn, SourceID: id, Requested: max(part, 1), Value: part,
			Mode: store.RefundClamp, Undo: sums(false),
		})
	}
	goodsDone, valueDone = goodsPaid, value
	out.refunds = append(out.refunds, store.RefundRequest{
		Key: "cancel:o", Source: store.RefundSourceOrderCancel, SourceID: "o", Mode: store.RefundRemainder, Undo: sums(true),
	})
	out.creditAt = rng.IntN(len(out.refunds) + 1)
	return out
}

type takenBack struct {
	refunded, commission, voucher int64
	unseen                        int
}

func (w *takenBack) add(series agreementSeries, commission int64, r store.Refund) {
	w.refunded += r.Value()
	toCommission, toVoucher := commission, series.platform
	switch {
	case w.refunded >= series.value:
	case r.Undo == nil:
		toCommission = undocalc.Share(commission, w.refunded, series.value)
		toVoucher = undocalc.Share(series.platform, w.refunded, series.value)
	case r.Undo.GoodsPaid == 0:
		if !r.Undo.AllGoods {
			toCommission = 0
		}
		toVoucher = min(r.Undo.VoucherUndone, series.platform)
	default:
		goods, voucher := r.Undo.GoodsUndone, r.Undo.VoucherUndone
		if unseen := w.refunded - r.Undo.ValueUndone; unseen > 0 {
			w.unseen++
			goods = min(goods+unseen, r.Undo.GoodsPaid)
			voucher = max(voucher, undocalc.Share(series.platform, goods, r.Undo.GoodsPaid))
		}
		toCommission = undocalc.Share(commission, goods, r.Undo.GoodsPaid)
		toVoucher = min(voucher, series.platform)
	}
	w.commission, w.voucher = max(w.commission, toCommission), max(w.voucher, toVoucher)
}

func entriesByRefund(t *testing.T, s stores, seller, paymentID string) []string {
	t.Helper()
	byType, _ := ledgerOf(t, s, seller)
	var out []string
	for typ, entries := range byType {
		for _, e := range entries {
			ref := e.ReferenceID
			if ref == paymentID {
				ref = "payment"
			}
			out = append(out, fmt.Sprintf("%s %s %d", ref, typ, e.Amount))
		}
	}
	slices.SortFunc(out, cmp.Compare[string])
	return out
}

func totalsByType(t *testing.T, s stores, seller string) map[string]int64 {
	t.Helper()
	byType, _ := ledgerOf(t, s, seller)
	out := map[string]int64{}
	for typ, entries := range byType {
		out[typ] = sumOf(entries)
	}
	return out
}

func TestAnySeriesBooksTheSameInBothStoresAndReconciles(t *testing.T) {
	pool := migratedPool(t)
	pg, memory := commissionStores(pool), inMemoryStores(t)
	books := store.NewReconcileBooks(pool)
	unseen := 0
	for seed := range uint64(150) {
		series := randomSeries(seed)
		order, seller := fmt.Sprintf("o-%d", seed), fmt.Sprintf("s-%d", seed)
		both := []stores{memory, pg}
		var ids [2]string
		for i, s := range both {
			ctx := context.Background()
			tx, err := s.payments.CreateTransaction(ctx, store.PaymentTransaction{
				OrderID: order, BuyerID: "buyer", Amount: series.value - series.xu, XuAmount: series.xu,
			})
			if err != nil {
				t.Fatalf("seed %d: %v", seed, err)
			}
			if tx, err = s.payments.UpdateTransactionStatus(ctx, tx.ID, store.PaymentStatusPaid, "MOCK"); err != nil {
				t.Fatalf("seed %d: %v", seed, err)
			}
			ids[i] = tx.ID
		}
		credited := false
		var booked []store.Refund
		for step := 0; step <= len(series.refunds); step++ {
			if step == series.creditAt {
				for _, s := range both {
					if _, err := s.settle.CreditSettlement(context.Background(), order, seller, withBreakdown(series.items, series.platform, 500)); err != nil {
						t.Fatalf("seed %d: credit: %v", seed, err)
					}
				}
				credited = true
			}
			if step < len(series.refunds) {
				var added [2]store.RefundResult
				for i, s := range both {
					req := series.refunds[step]
					req.PaymentID, req.Key = ids[i], fmt.Sprintf("%s:%d", req.Key, seed)
					if req.Mode == store.RefundStrict {
						got, err := s.payments.GetTransaction(context.Background(), ids[i])
						if err != nil {
							t.Fatalf("seed %d: %v", seed, err)
						}
						req.Requested = min(req.Requested, got.Value()-got.RefundedValue())
						if req.Requested == 0 {
							continue
						}
					}
					res, err := s.settle.ApplyRefund(context.Background(), req)
					if err != nil {
						t.Fatalf("seed %d: %s: %v", seed, req.Key, err)
					}
					added[i] = res
				}
				if added[1].Created {
					booked = append(booked, added[1].Refund)
				}
			}
			got, want := entriesByRefund(t, pg, seller, ids[1]), entriesByRefund(t, memory, seller, ids[0])
			if !slices.Equal(got, want) {
				t.Fatalf("seed %d step %d: postgres %v, memory %v", seed, step, got, want)
			}
			if credited {
				totals := totalsByType(t, pg, seller)
				commission := -totals[store.LedgerTypeCommission]
				var expected takenBack
				for _, r := range booked {
					if r.Value() > 0 {
						expected.add(series, commission, r)
					}
				}
				if step == len(series.refunds) {
					unseen += expected.unseen
				}
				gotBack := map[string]int64{
					"commission": totals[store.LedgerTypeCommissionReversal], "voucher": -totals[store.LedgerTypePlatformVoucherClawback],
				}
				if wantBack := map[string]int64{"commission": expected.commission, "voucher": expected.voucher}; !maps.Equal(gotBack, wantBack) {
					t.Fatalf("seed %d step %d: taken back %v, want %v", seed, step, gotBack, wantBack)
				}
			}
			wrong, err := books.RefundErrors(context.Background(), time.Time{}, time.Time{}, []string{ids[1]})
			if err != nil || len(wrong) != 0 {
				t.Fatalf("seed %d step %d: reconciliation %+v, %v", seed, step, wrong, err)
			}
		}
	}
	if unseen < 20 {
		t.Fatalf("only %d undos after an unseen direct refund left a rest", unseen)
	}
}
