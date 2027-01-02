package payment_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
)

func TestPayoutBanksAreTheSharedList(t *testing.T) {
	raw, err := os.ReadFile("../../../../../contracts/testdata/payout-banks.json")
	if err != nil {
		t.Fatal(err)
	}
	var banks []struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(raw, &banks); err != nil {
		t.Fatal(err)
	}
	want := make([]string, len(banks))
	for i, b := range banks {
		want[i] = b.Code
	}
	if got := payment.PayoutBankCodes(); !slices.Equal(got, want) {
		t.Errorf("bank codes = %v, want %v", got, want)
	}
}

func TestRequestPayoutRefusesAnUnknownBankBeforeTheDebit(t *testing.T) {
	ctx := context.Background()
	svc, wallets, ledger := setupWalletService()
	credit(ctx, t, ledger, "seller-bank", 500000)
	for _, code := range []string{"vcb", "Vietcombank", "XYZ", "VCB "} {
		if _, err := svc.RequestPayout(ctx, "seller-bank", 1000, code, "100001", "A", "k-1"); !errors.Is(err, payment.ErrUnknownBank) {
			t.Errorf("bank %q: err = %v, want ErrUnknownBank", code, err)
		}
	}
	if debits, rows, balance := payoutTotals(ctx, t, ledger, wallets, "seller-bank"); debits != 0 || rows != 0 || balance != 500000 {
		t.Errorf("after the refusals: %d debits, %d payouts, balance %d, want 0, 0 and 500000", debits, rows, balance)
	}
}
