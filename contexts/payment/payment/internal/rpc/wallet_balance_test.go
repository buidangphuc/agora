package rpc_test

import (
	"testing"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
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
