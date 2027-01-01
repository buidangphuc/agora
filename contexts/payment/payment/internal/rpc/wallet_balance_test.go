package rpc_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func wallet(t *testing.T, e *feeEnv) *paymentv1.GetWalletBalanceResponse {
	t.Helper()
	res, err := e.h.GetWalletBalance(feeSellerCtx(t.Context()), &paymentv1.GetWalletBalanceRequest{})
	if err != nil {
		t.Fatalf("GetWalletBalance: %v", err)
	}
	return res
}

func TestTheWalletSplitsFreeAndHeldMoney(t *testing.T) {
	for _, backend := range feeBackends() {
		t.Run(backend, func(t *testing.T) {
			e := newFeeEnv(t.Context(), t, backend)
			e.seed(t.Context(), t, 300000)
			e.seedHeld(t.Context(), t, 500000)
			if got := wallet(t, e); got.GetBalance() != 800000 || got.GetWithdrawable() != 300000 || got.GetHeld() != 500000 {
				t.Fatalf("wallet = %v, want 800000, 300000 and 500000", got)
			}
		})
	}
}

func TestHeldMoneyIsAtMostTheBalance(t *testing.T) {
	for _, backend := range feeBackends() {
		t.Run(backend, func(t *testing.T) {
			e := newFeeEnv(t.Context(), t, backend)
			e.seedHeld(t.Context(), t, 500000)
			if _, err := e.h.ChargeSellerFee(svcCtx(t.Context()), feeReq(199000, "sub:a:1")); err != nil {
				t.Fatal(err)
			}
			if got := wallet(t, e); got.GetHeld() != 301000 || got.GetWithdrawable() != 0 {
				t.Fatalf("wallet = %v, want held 301000 and nothing to withdraw", got)
			}
		})
	}
}

func TestTheWalletNamesItsDebt(t *testing.T) {
	ctx := t.Context()
	pool := feePool(ctx, t)
	money := storetest.Money(pool)
	st := newStores()
	svc, err := payment.NewService(st.payRepo, st.wallets, &mockOrderClient{orders: map[string]*orderv1.Order{}}, discardLogger(),
		st.writer, st.attempts, store.NewPostgresLedgerRepository(pool), st.settlement,
		payment.WithCorrections(store.NewPostgresCorrections(pool, money)))
	if err != nil {
		t.Fatal(err)
	}
	h := newHandler(t, svc, permissiveAudit)
	refund := func(seller string, amount int64) books.Batch {
		return books.Batch{
			ID: "undo:" + seller + ":u", Kind: books.KindUndo, SellerID: seller, OrderID: "order-" + seller, ReferenceID: "u",
			Lines: []books.Line{{Account: books.Seller, Amount: -amount}, {Account: books.BuyerMoney, Amount: amount}},
		}
	}
	for _, seller := range []string{"owes", "even", "rowless"} {
		if err := storetest.Write(ctx, pool, storetest.Sale("order-"+seller, seller, 1000)); err != nil {
			t.Fatal(err)
		}
	}
	if err := storetest.Write(ctx, pool, refund("rowless", 1200)); err != nil {
		t.Fatal(err)
	}
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		b := refund("owes", 1500)
		if _, err := books.Write(ctx, tx, b); err != nil {
			return err
		}
		return money.AfterEntries(ctx, tx, store.Entered{SellerID: "owes", Batches: []books.Batch{b}})
	}); err != nil {
		t.Fatal(err)
	}
	read := func(ctx context.Context, seller string) *paymentv1.GetWalletBalanceResponse {
		t.Helper()
		res, err := h.GetWalletBalance(ctx, &paymentv1.GetWalletBalanceRequest{SellerId: seller})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	for who, caller := range map[string]context.Context{
		"the seller":  sellerCtx("owes"),
		"wallet.view": principalCtx("staff-3", auth.TypeUser, staffperm.WalletView),
	} {
		got := read(caller, "owes")
		if got.GetBalance() != -500 || got.GetDebt().GetCause() != paymentv1.SellerDebtCause_SELLER_DEBT_CAUSE_REFUND ||
			got.GetDebt().GetOrderId() != "order-owes" || got.GetDebt().GetOpenedAt() == nil {
			t.Errorf("%s: %v", who, got)
		}
	}
	if got := read(sellerCtx("even"), "even"); got.GetBalance() != 1000 || got.GetDebt() != nil {
		t.Errorf("without a debt: %v", got)
	}
	if got := read(sellerCtx("rowless"), "rowless"); got.GetBalance() != -200 || got.GetDebt() != nil {
		t.Errorf("without a row: %v", got)
	}
}
