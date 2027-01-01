package rpc_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

func (e *feeEnv) ruleCash(t *testing.T, id, seller string, amount int64) {
	t.Helper()
	in := store.UndoAsked{
		Undo: store.Undo{
			Undo: books.Undo{
				ID: "return:" + id, OrderID: "debt-" + id, SellerID: seller, Kind: orderv1.UndoKind_UNDO_KIND_RETURN,
				Channel: orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH, BorneBy: orderv1.UndoBearer_UNDO_BEARER_SELLER,
				OrderValue: amount, Goods: amount, Money: amount, GoodsPaid: amount, GoodsUndone: amount,
			},
			ReturnID: id, Asked: amount,
		},
		CashState: orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED,
	}
	if _, err := e.settle.BookUndo(t.Context(), in); err != nil {
		t.Fatal(err)
	}
}

func (e *feeEnv) endCash(t *testing.T, id string) {
	t.Helper()
	if err := e.settle.MoveUndoCash(t.Context(), "return:"+id, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE); err != nil {
		t.Fatal(err)
	}
}

func wantWallet(t *testing.T, got *paymentv1.GetWalletBalanceResponse, withdrawable, held, ruled int64) {
	t.Helper()
	if got.GetWithdrawable() != withdrawable || got.GetHeld() != held || got.GetHeldForRulings() != ruled {
		t.Fatalf("wallet = %v, want withdrawable %d, held %d, for rulings %d", got, withdrawable, held, ruled)
	}
}

func TestTheWalletNamesWhatARulingHolds(t *testing.T) {
	for _, backend := range feeBackends() {
		t.Run(backend, func(t *testing.T) {
			e := newFeeEnv(t.Context(), t, backend)
			e.seed(t.Context(), t, 300000)
			e.seedHeld(t.Context(), t, 69517)
			e.ruleCash(t, "d1", feeSeller, 75290)
			wantWallet(t, wallet(t, e), 224710, 144807, 75290)
			e.endCash(t, "d1")
			wantWallet(t, wallet(t, e), 300000, 69517, 0)
		})
	}
}

func TestARulingNamesNoMoreThanTheWalletHas(t *testing.T) {
	for _, backend := range feeBackends() {
		t.Run(backend, func(t *testing.T) {
			e := newFeeEnv(t.Context(), t, backend)
			e.seed(t.Context(), t, 300000)
			e.seedHeld(t.Context(), t, 69517)
			e.ruleCash(t, "d1", feeSeller, 75290)
			if _, err := e.h.ChargeSellerFee(svcCtx(t.Context()), feeReq(299000, "sub:a:1")); err != nil {
				t.Fatal(err)
			}
			wantWallet(t, wallet(t, e), 0, 70517, 70517)

			e.ruleCash(t, "d2", "empty", 75290)
			ctx := principalCtx("empty", auth.TypeUser, "payment:read")
			got, err := e.h.GetWalletBalance(ctx, &paymentv1.GetWalletBalanceRequest{})
			if err != nil {
				t.Fatal(err)
			}
			wantWallet(t, got, 0, 0, 0)
		})
	}
}
