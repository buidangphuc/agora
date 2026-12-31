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
	sale                   undocalc.Calc
	refunds                []store.RefundRequest
	actual                 []undocalc.Done
	counted                []undocalc.Done
	creditAt               int
}

func randomSeries(t *testing.T, seed uint64) agreementSeries {
	t.Helper()
	rng := rand.New(rand.NewPCG(seed, 11))
	upTo := func(n int64) int64 {
		if n <= 0 {
			return 0
		}
		return rng.Int64N(n + 1)
	}
	items, shipping := 1+rng.Int64N(500000), upTo(50000)
	platform := upTo(items)
	if rng.IntN(4) == 0 {
		shipping = 1 + upTo(50000)
		platform = items + upTo(shipping-1)
	}
	value := items + shipping - platform
	if value == 0 {
		value, shipping = 1, shipping+1
	}
	xu := upTo(value)
	sale, err := undocalc.New(undocalc.Sale{
		Lines: []undocalc.Line{{Quantity: 1, Net: items}}, ShippingFee: shipping, PlatformVoucher: platform, Xu: xu,
	})
	if err != nil {
		t.Fatalf("seed %d: %v", seed, err)
	}
	goodsPaid, shippingPaid := sale.GoodsPaid(), sale.ShippingPaid()
	out := agreementSeries{value: value, items: items, platform: platform, xu: xu, sale: sale}
	var counted undocalc.Done
	var actual undocalc.Done
	take := func(done *undocalc.Done, goods, ship int64) {
		done.Goods = min(goodsPaid, done.Goods+goods)
		done.Shipping = min(shippingPaid, done.Shipping+ship)
	}
	sums := func(all bool) *store.UndoSums {
		counted.GoodsClosed, counted.ShippingClosed = all, all
		return &store.UndoSums{
			GoodsPaid: goodsPaid, GoodsUndone: counted.Goods, VoucherUndone: sale.Undone(counted).Voucher, AllGoods: all,
			ValueUndone: counted.Goods + counted.Shipping,
		}
	}
	add := func(req store.RefundRequest) {
		out.refunds = append(out.refunds, req)
		out.actual = append(out.actual, actual)
		out.counted = append(out.counted, counted)
	}
	for i := range rng.IntN(6) {
		id := fmt.Sprint(i)
		if rng.IntN(3) == 0 {
			amount := 1 + upTo(value/2)
			goods := min(amount, goodsPaid-actual.Goods)
			take(&actual, goods, amount-goods)
			if rng.IntN(2) == 0 {
				seen := min(amount, goodsPaid-counted.Goods)
				take(&counted, seen, amount-seen)
			}
			add(store.RefundRequest{
				Key: "rpc:" + id, Source: store.RefundSourceSellerOrAdmin, SourceID: id, Requested: amount, Mode: store.RefundStrict,
			})
			continue
		}
		part := upTo(goodsPaid - counted.Goods)
		ship := int64(0)
		if rng.IntN(3) == 0 {
			ship = upTo(shippingPaid - counted.Shipping)
		}
		take(&counted, part, ship)
		take(&actual, part, ship)
		req := store.RefundRequest{
			Key: "return:" + id, Source: store.RefundSourceReturn, SourceID: id, Requested: max(part+ship, 1), Value: part + ship,
			Mode: store.RefundClamp, Undo: sums(false),
		}
		if rng.IntN(3) == 0 && part+ship > 0 {
			req.Key, req.Source = "rpc:g"+id, store.RefundSourceSellerOrAdmin
			req.Undo.AllGoods = goodsPaid > 0 && counted.Goods == goodsPaid
		}
		add(req)
	}
	counted = undocalc.Done{Goods: goodsPaid, Shipping: shippingPaid}
	actual = counted
	last := sums(true)
	add(store.RefundRequest{
		Key: "cancel:o", Source: store.RefundSourceOrderCancel, SourceID: "o", Mode: store.RefundRemainder, Undo: last,
	})
	out.creditAt = rng.IntN(len(out.refunds) + 1)
	return out
}

type takenBack struct {
	refunded, commission, voucher int64
	unseen, shippingUnseen        int
}

func (w *takenBack) add(series agreementSeries, commission int64, step int, r store.Refund) {
	w.refunded += r.Value()
	toCommission, toVoucher := commission, series.platform
	goodsPaid := series.sale.GoodsPaid()
	actual, counted := series.actual[step], series.counted[step]
	unseen := r.Undo != nil && actual.Goods+actual.Shipping > counted.Goods+counted.Shipping
	switch {
	case w.refunded >= series.value && (r.Undo == nil || goodsPaid > 0 || r.Undo.AllGoods || unseen):
	case r.Undo == nil:
		toCommission = undocalc.Share(commission, w.refunded, series.value)
		toVoucher = undocalc.Share(series.platform, w.refunded, series.value)
	case goodsPaid == 0:
		toVoucher = series.sale.Undone(counted).Voucher
		if !r.Undo.AllGoods {
			toCommission = 0
		}
		if unseen && series.sale.Undone(actual).Voucher > toVoucher {
			w.shippingUnseen++
		}
	default:
		if unseen {
			w.unseen++
		}
		toCommission = undocalc.Share(commission, actual.Goods, goodsPaid)
		toVoucher = series.sale.Undone(actual).Voucher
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
	unseen, shippingUnseen := 0, 0
	for seed := range uint64(150) {
		series := randomSeries(t, seed)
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
		var bookedAt []int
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
					bookedAt = append(bookedAt, step)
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
				for i, r := range booked {
					if r.Value() > 0 {
						expected.add(series, commission, bookedAt[i], r)
					}
				}
				if step == len(series.refunds) {
					unseen += expected.unseen
					shippingUnseen += expected.shippingUnseen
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
	if shippingUnseen == 0 {
		t.Fatal("no series left the voucher of an unseen shipping refund to the next refund")
	}
}
