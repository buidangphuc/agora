package store_test

import (
	"context"
	"testing"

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

func apply(t *testing.T, s stores, req store.RefundRequest) {
	t.Helper()
	if _, err := s.settle.ApplyRefund(context.Background(), req); err != nil {
		t.Fatalf("%s: %v", req.Key, err)
	}
}

func undoReturnRequest(paymentID, key string, value, valueUndone, goodsUndone, voucherUndone int64, all bool) store.RefundRequest {
	return store.RefundRequest{
		PaymentID: paymentID, Key: key, Source: store.RefundSourceReturn, SourceID: key, Requested: value, Value: value, Mode: store.RefundClamp,
		Undo: &store.UndoSums{GoodsPaid: 397000, GoodsUndone: goodsUndone, VoucherUndone: voucherUndone, AllGoods: all, ValueUndone: valueUndone},
	}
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
				tx, credit := workedPayment(t, s, creditFirst)
				apply(t, s, undoReturnRequest(tx.ID, "return:r1", 82396, 82396, 82396, 10377, false))
				apply(t, s, undoReturnRequest(tx.ID, "return:r2", 346604, 429000, 397000, 50000, true))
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

func TestUndoRefundsAfterADirectRefundOfTheWorkedExample(t *testing.T) {
	for name, creditFirst := range map[string]bool{"credit first": true, "undos first": false} {
		t.Run(name, func(t *testing.T) {
			eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
				tx, credit := workedPayment(t, s, creditFirst)
				if _, err := rpcRefund(context.Background(), s, tx.ID, "d", 100000); err != nil {
					t.Fatal(err)
				}
				apply(t, s, undoReturnRequest(tx.ID, "return:r1", 82396, 182396, 182396, 22971, false))
				apply(t, s, store.RefundRequest{
					PaymentID: tx.ID, Key: "cancel:o", Source: store.RefundSourceOrderCancel, SourceID: "o", Mode: store.RefundRemainder,
					Undo: &store.UndoSums{GoodsPaid: 397000, GoodsUndone: 397000, VoucherUndone: 50000, AllGoods: true, ValueUndone: 429000},
				})
				if !creditFirst {
					credit()
				}
				wantRefundEntries(t, s, "rpc:d", wantEntries{91376, 8624, 11655, 5209})
				wantRefundEntries(t, s, "return:r1", wantEntries{75289, 7107, 11316, 5059})
				wantRefundEntries(t, s, "cancel:o", wantEntries{225335, 21269, 27029, 12082})
				if _, bal := ledgerOf(t, s, "seller"); bal != 0 {
					t.Fatalf("balance %d, want 0", bal)
				}
			})
		})
	}
}

func TestUndoColumnsAreKeptAndGuarded(t *testing.T) {
	s, pool := commissionPostgres(t)
	tx, _ := workedPayment(t, s, false)
	apply(t, s, undoReturnRequest(tx.ID, "return:r1", 82396, 82396, 82396, 10377, false))
	got, err := s.settle.ListRefunds(context.Background(), tx.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Undo == nil || *got[0].Undo != (store.UndoSums{GoodsPaid: 397000, GoodsUndone: 82396, VoucherUndone: 10377, ValueUndone: 82396}) {
		t.Fatalf("refunds %+v", got)
	}
	wantCode(t, pool, "23514", "a part of the sums", `UPDATE payment_refunds SET undo_goods_paid = NULL WHERE id = 'return:r1'`)
	wantCode(t, pool, "23514", "more goods undone than paid", `UPDATE payment_refunds SET undo_goods_undone = 397001 WHERE id = 'return:r1'`)
	wantCode(t, pool, "23514", "a negative voucher", `UPDATE payment_refunds SET undo_voucher_undone = -1 WHERE id = 'return:r1'`)
	wantCode(t, pool, "23514", "a negative value undone", `UPDATE payment_refunds SET undo_value_undone = -1 WHERE id = 'return:r1'`)
}

func TestAnUndoBookedAfterALaterUndoTakesNothingForTheLaterOne(t *testing.T) {
	for name, creditFirst := range map[string]bool{"credit first": true, "undos first": false} {
		t.Run(name, func(t *testing.T) {
			eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
				tx, credit := workedPayment(t, s, creditFirst)
				apply(t, s, undoReturnRequest(tx.ID, "return:r2", 132000, 182000, 150000, 18891, false))
				apply(t, s, undoReturnRequest(tx.ID, "return:r1", 50000, 50000, 50000, 6297, false))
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

func TestAnUnseenDirectRefundOfShippingLeavesItsVoucherToTheNextRefund(t *testing.T) {
	for name, creditFirst := range map[string]bool{"credit first": true, "undos first": false} {
		t.Run(name, func(t *testing.T) {
			eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
				ctx := context.Background()
				tx, err := s.payments.CreateTransaction(ctx, store.PaymentTransaction{OrderID: "o", BuyerID: "buyer", Amount: 10000})
				if err != nil {
					t.Fatal(err)
				}
				if tx, err = s.payments.UpdateTransactionStatus(ctx, tx.ID, store.PaymentStatusPaid, "MOCK"); err != nil {
					t.Fatal(err)
				}
				credit := func() {
					if _, err := s.settle.CreditSettlement(ctx, "o", "seller", withBreakdown(80000, 100000, 500)); err != nil {
						t.Fatal(err)
					}
				}
				if creditFirst {
					credit()
				}
				if _, err := rpcRefund(ctx, s, tx.ID, "d", 1000); err != nil {
					t.Fatal(err)
				}
				apply(t, s, store.RefundRequest{
					PaymentID: tx.ID, Key: "return:r1", Source: store.RefundSourceReturn, SourceID: "r1", Requested: 5000, Value: 5000, Mode: store.RefundClamp,
					Undo: &store.UndoSums{VoucherUndone: 10000, ValueUndone: 5000},
				})
				if !creditFirst {
					credit()
				}
				if got := -totalsByType(t, s, "seller")[store.LedgerTypePlatformVoucherClawback]; got != 10000 {
					t.Fatalf("voucher back %d, want 10000", got)
				}
				apply(t, s, store.RefundRequest{
					PaymentID: tx.ID, Key: "cancel:o", Source: store.RefundSourceOrderCancel, SourceID: "o", Mode: store.RefundRemainder,
					Undo: &store.UndoSums{VoucherUndone: 100000, AllGoods: true, ValueUndone: 10000},
				})
				if got := -totalsByType(t, s, "seller")[store.LedgerTypePlatformVoucherClawback]; got != 100000 {
					t.Fatalf("voucher back %d, want 100000", got)
				}
			})
		})
	}
}

func TestAGoodwillRefundIsNotCountedAsOneThatOrderHadNotSeen(t *testing.T) {
	for name, creditFirst := range map[string]bool{"credit first": true, "undos first": false} {
		t.Run(name, func(t *testing.T) {
			eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
				tx, credit := workedPayment(t, s, creditFirst)
				later := undoReturnRequest(tx.ID, "rpc:g1", 132000, 182000, 150000, 18891, false)
				later.Source, later.SourceID = store.RefundSourceSellerOrAdmin, "g1"
				apply(t, s, later)
				apply(t, s, undoReturnRequest(tx.ID, "return:r1", 50000, 50000, 50000, 6297, false))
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
