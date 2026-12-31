package store_test

import (
	"slices"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/sqlguard"
)

// cleared are the files of the service that the guard holds so far.
var cleared = []string{
	"events/account_status.go", "payment/obligations.go", "payment/payout.go", "payment/payout_queue.go", "payment/seller_fee.go",
	"payment/wallet_ledger.go", "rpc/order_settlement.go", "rpc/payout_obligations.go", "rpc/payout_queue.go", "rpc/payout_resolve.go",
	"rpc/seller_fee.go", "rpc/wallet_ledger.go", "store/account_status.go", "store/holdback.go", "store/ledger.go", "store/ledger_lines.go",
	"store/obligations.go", "store/order_settlement.go", "store/payout_tx.go", "store/wallet.go", "store/wallet_debt.go", "store/xu_income.go",
	"store/cod_share.go", "store/refund.go", "store/released_order.go", "store/settlement.go", "store/undo.go", "store/undo_book.go",
	"store/undo_ledger.go",
}

func TestNoSQLOfThePaymentServiceTypesACode(t *testing.T) {
	found, err := sqlguard.Find("..")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		if slices.Contains(cleared, f.File) {
			t.Errorf("%s:%d types a code value into SQL: %s", f.File, f.Line, f.Text)
		}
	}
}
