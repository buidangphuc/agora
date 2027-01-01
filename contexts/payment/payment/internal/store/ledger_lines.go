package store

import (
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

type walletLine struct {
	kind    books.Kind
	account books.Account
	typ     paymentv1.WalletTransactionType
}

// walletLines says under which type a seller reads an account of Agora that a batch of a kind touches.
var walletLines = []walletLine{
	{books.KindSale, books.BuyerMoney, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_ORDER_SETTLEMENT},
	{books.KindSale, books.XuCost, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_ORDER_SETTLEMENT},
	{books.KindSale, books.VoucherCost, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_ORDER_SETTLEMENT},
	{books.KindSale, books.Commission, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COMMISSION},
	{books.KindCodSale, books.XuCost, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COD_PLATFORM_SHARE},
	{books.KindCodSale, books.VoucherCost, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COD_PLATFORM_SHARE},
	{books.KindUndo, books.BuyerMoney, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_REFUND_DEDUCTION},
	{books.KindUndo, books.XuCost, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_XU_CLAWBACK},
	{books.KindUndo, books.VoucherCost, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_PLATFORM_VOUCHER_CLAWBACK},
	{books.KindUndo, books.Commission, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COMMISSION_REVERSAL},
	{books.KindCodUndo, books.XuCost, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COD_SHARE_REVERSAL},
	{books.KindCodUndo, books.VoucherCost, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COD_SHARE_REVERSAL},
	{books.KindCompensation, books.Compensation, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COMPENSATION},
	{books.KindCompensationCash, books.Compensation, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COMPENSATION},
	{books.KindCompensationBack, books.Compensation, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_COMPENSATION},
	{books.KindPayout, books.Bank, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_PAYOUT},
	{books.KindPayoutBack, books.Bank, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_PAYOUT},
	{books.KindFee, books.Fee, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_SUBSCRIPTION_FEE},
	{books.KindAdjustment, books.Adjustment, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_ADJUSTMENT},
	{books.KindRepayment, books.Bank, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_DEBT_REPAID},
	{books.KindWriteOff, books.Adjustment, paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_DEBT_WRITTEN_OFF},
}

var payoutKinds = []string{string(books.KindPayout), string(books.KindPayoutBack)}

// LineOf is the type of the wallet line of an account in a batch of a kind.
func LineOf(kind books.Kind, account books.Account) (paymentv1.WalletTransactionType, bool) {
	for _, l := range walletLines {
		if l.kind == kind && l.account == account {
			return l.typ, true
		}
	}
	return paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_UNSPECIFIED, false
}

func walletLineColumns() (kinds, accounts []string, types []int32) {
	for _, l := range walletLines {
		kinds, accounts, types = append(kinds, string(l.kind)), append(accounts, string(l.account)), append(types, int32(l.typ))
	}
	return kinds, accounts, types
}

// NewWalletEntry is one line of a batch as the seller reads it; payout is the status of the payout of a payout batch.
func NewWalletEntry(sellerID, batchID, orderID, referenceID string, typ paymentv1.WalletTransactionType, amount, batchAmount int64, payout PayoutStatus, at time.Time) LedgerEntry {
	name := strings.ToUpper(enumtext.Of(typ))
	return LedgerEntry{
		ID: batchID + "/" + name, SellerID: sellerID, Type: name, Amount: amount,
		Status: payoutLineStatus(payout), ReferenceID: referenceID, CreatedAt: at,
		BatchID: batchID, OrderID: orderID, BatchAmount: batchAmount,
	}
}

func payoutLineStatus(s PayoutStatus) string {
	switch s {
	case PayoutStatusPending, PayoutStatusProcessing:
		return LedgerStatusPending
	case PayoutStatusRejected:
		return LedgerStatusRejected
	case paymentv1.PayoutStatus_PAYOUT_STATUS_FAILED:
		return LedgerStatusFailed
	default:
		return LedgerStatusCompleted
	}
}
