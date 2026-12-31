package store_test

import (
	"context"
	"sync"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

type wantEntries struct{ money, xu, voucher, commission int64 }

func workedPayment(t *testing.T, s stores, credited bool) (store.PaymentTransaction, func()) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.payments.CreateTransaction(ctx, store.PaymentTransaction{OrderID: "o", BuyerID: "buyer", Amount: 392000, XuAmount: 37000})
	if err != nil {
		t.Fatal(err)
	}
	if tx, err = s.payments.UpdateTransactionStatus(ctx, tx.ID, store.PaymentStatusPaid, "MOCK"); err != nil {
		t.Fatal(err)
	}
	if err := s.receive(tx); err != nil {
		t.Fatal(err)
	}
	credit := func() {
		if _, err := s.settle.CreditSettlement(ctx, "o", "seller", withBreakdown(447000, 50000, 500)); err != nil {
			t.Fatal(err)
		}
	}
	if credited {
		credit()
	}
	return tx, credit
}

func apply(t *testing.T, s stores, in store.UndoAsked) {
	t.Helper()
	got, err := s.settle.BookUndo(context.Background(), in)
	if err != nil || got.State != paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED {
		t.Fatalf("%s: %+v %v", in.Undo.ID, got, err)
	}
}

func workedUndo(id string, before, value, shipping, goodsUndone, voucher int64) store.UndoAsked {
	kind := orderv1.UndoKind_UNDO_KIND_RETURN
	switch id[:3] {
	case "rpc":
		kind = orderv1.UndoKind_UNDO_KIND_GOODWILL
	case "can":
		kind = orderv1.UndoKind_UNDO_KIND_CANCEL
	}
	xu := undocalc.Share(37000, before+value, 429000) - undocalc.Share(37000, before, 429000)
	return store.UndoAsked{Undo: store.Undo{Undo: books.Undo{
		ID: id, OrderID: "o", SellerID: "seller", Kind: kind, Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER,
		BorneBy: orderv1.UndoBearer_UNDO_BEARER_SELLER, Before: before, OrderValue: 429000, Goods: value - shipping, Shipping: shipping,
		Money: value - xu, Xu: xu, Voucher: voucher, VoucherGoods: voucher, GoodsPaid: 397000, GoodsUndone: goodsUndone,
		AllGoodsUndone: goodsUndone == 397000,
	}, Asked: value}}
}

func wantRefundEntries(t *testing.T, s stores, key string, want wantEntries) {
	t.Helper()
	got, _ := ledgerOf(t, s, "seller")
	wantOne(t, ofRef(got[store.LedgerTypeRefundDeduction], key), -want.money, key)
	wantOne(t, ofRef(got[store.LedgerTypeXuClawback], key), -want.xu, key)
	wantOne(t, ofRef(got[store.LedgerTypePlatformVoucherClawback], key), -want.voucher, key)
	wantOne(t, ofRef(got[store.LedgerTypeCommissionReversal], key), want.commission, key)
}

func ofRef(entries []store.LedgerEntry, ref string) []store.LedgerEntry {
	var out []store.LedgerEntry
	for _, e := range entries {
		if e.ReferenceID == ref {
			out = append(out, e)
		}
	}
	return out
}

func TestUndoRefundsOfTheWorkedExample(t *testing.T) {
	for name, creditFirst := range map[string]bool{"credit first": true, "undos first": false} {
		t.Run(name, func(t *testing.T) {
			eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
				_, credit := workedPayment(t, s, creditFirst)
				apply(t, s, workedUndo("return:r1", 0, 82396, 0, 82396, 10377))
				apply(t, s, workedUndo("return:r2", 82396, 346604, 32000, 397000, 39623))
				if !creditFirst {
					credit()
				}
				wantRefundEntries(t, s, "return:r1", wantEntries{75290, 7106, 10377, 4638})
				wantRefundEntries(t, s, "return:r2", wantEntries{316710, 29894, 39623, 17712})
				if _, bal := ledgerOf(t, s, "seller"); bal != 0 {
					t.Fatalf("balance %d, want 0", bal)
				}
			})
		})
	}
}

func TestUndoRefundsAfterAGoodwillRefundOfTheWorkedExample(t *testing.T) {
	for name, creditFirst := range map[string]bool{"credit first": true, "undos first": false} {
		t.Run(name, func(t *testing.T) {
			eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
				_, credit := workedPayment(t, s, creditFirst)
				apply(t, s, workedUndo("rpc:d", 0, 100000, 0, 100000, 12594))
				apply(t, s, workedUndo("return:r1", 100000, 82396, 0, 182396, 10377))
				apply(t, s, workedUndo("cancel:o", 182396, 246604, 32000, 397000, 27029))
				if !creditFirst {
					credit()
				}
				wantRefundEntries(t, s, "rpc:d", wantEntries{91376, 8624, 12594, 5629})
				wantRefundEntries(t, s, "return:r1", wantEntries{75289, 7107, 10377, 4639})
				wantRefundEntries(t, s, "cancel:o", wantEntries{225335, 21269, 27029, 12082})
				if _, bal := ledgerOf(t, s, "seller"); bal != 0 {
					t.Fatalf("balance %d, want 0", bal)
				}
			})
		})
	}
}

func TestAnUndoBookedAfterALaterUndoTakesNothingForTheLaterOne(t *testing.T) {
	for name, creditFirst := range map[string]bool{"credit first": true, "undos first": false} {
		t.Run(name, func(t *testing.T) {
			eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
				_, credit := workedPayment(t, s, creditFirst)
				apply(t, s, workedUndo("return:r2", 50000, 100000, 0, 150000, 12594))
				apply(t, s, workedUndo("return:r1", 0, 50000, 0, 50000, 6297))
				if !creditFirst {
					credit()
				}
				totals := totalsByType(t, s, "seller")
				commission, voucher := totals[store.LedgerTypeCommissionReversal], -totals[store.LedgerTypePlatformVoucherClawback]
				if commission != 8444 || voucher != 18891 {
					t.Fatalf("commission %d and voucher %d back, want 8444 and 18891", commission, voucher)
				}
			})
		})
	}
}

func TestAnUndoOfARefundedPaymentIsRefused(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		tx := credited(t, s, "o-full", 500000)
		if _, err := rpcRefund(context.Background(), s, tx.ID, "all", 500000); err != nil {
			t.Fatal(err)
		}
		res, err := rpcRefund(context.Background(), s, tx.ID, "more", 1000)
		if err == nil || res.Answer.Code != paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_PAYMENT {
			t.Fatalf("second refund: %+v %v", res, err)
		}
		got, bal := ledgerOf(t, s, "seller")
		wantOne(t, got[store.LedgerTypeRefundDeduction], -500000, "rpc:all")
		if bal != 0 {
			t.Fatalf("balance %d, want 0", bal)
		}
	})
}

func TestUndosAtOnceNeverPassThePayment(t *testing.T) {
	pool := migratedPool(t)
	ledger := creditedOrder(t, pool, 500000)
	var wg sync.WaitGroup
	states := make([]paymentv1.UndoBookingState, 8)
	for i := range states {
		wg.Go(func() {
			got, err := ledger.BookUndo(context.Background(), returnAsked(string(rune('a'+i)), 500000, 0, 125000))
			if err != nil {
				t.Error(err)
			}
			states[i] = got.State
		})
	}
	wg.Wait()
	booked := 0
	for _, s := range states {
		if s == paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED {
			booked++
		}
	}
	if got := booksState(t, pool); booked != 4 || got[1] != 4 || got[2] != 5 || got[3] != 500000 {
		t.Fatalf("%d booked, state %v", booked, got)
	}
}

func TestAnUndoBookedAfterALaterUndoKeepsItsParts(t *testing.T) {
	for name, creditFirst := range map[string]bool{"credit first": true, "credit last": false} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			pool := migratedPool(t)
			ledger := paidOrder(t, pool, 397000)
			credit := func() {
				if _, err := ledger.CreditSettlement(ctx, "o", "s1", store.Commissionable{OK: true, Base: 397000, RateBps: 563, PlatformDiscount: 50000}); err != nil {
					t.Fatal(err)
				}
			}
			if creditFirst {
				credit()
			}
			later, earlier := returnAsked("later", 397000, 50000, 132000), returnAsked("earlier", 397000, 0, 50000)
			later.Undo.Voucher, earlier.Undo.Voucher = 16624, 6297
			for _, in := range []store.UndoAsked{later, earlier} {
				if _, err := ledger.BookUndo(ctx, in); err != nil {
					t.Fatal(err)
				}
			}
			if !creditFirst {
				credit()
			}
			commission := books.CommissionAmount(397000, 563)
			for id, want := range map[string][2]int64{
				"return:later":   {16624, undocalc.Share(commission, 182000, 397000) - undocalc.Share(commission, 50000, 397000)},
				"return:earlier": {6297, undocalc.Share(commission, 50000, 397000)},
			} {
				var voucher, back int64
				if err := pool.QueryRow(ctx, `SELECT e.amount, u.commission_back FROM payment_undos u
					JOIN ledger_entries e ON e.batch_id = 'undo:' || u.undo_id AND e.account = 'voucher_cost' WHERE u.undo_id = $1`, id).
					Scan(&voucher, &back); err != nil {
					t.Fatal(err)
				}
				if voucher != want[0] || back != want[1] {
					t.Errorf("%s: voucher %d and commission %d, want %v", id, voucher, back, want)
				}
			}
		})
	}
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
