package store

import "github.com/buidangphuc/agora/packages/go/pkg/undocalc"

const (
	LedgerTypePlatformVoucherClawback = "PLATFORM_VOUCHER_CLAWBACK"
	LedgerTypeXuClawback              = "XU_CLAWBACK"
)

func ClawbackEntry(sellerID, refundKey string, amount int64) LedgerEntry {
	return LedgerEntry{
		SellerID:    sellerID,
		Type:        LedgerTypePlatformVoucherClawback,
		Amount:      -amount,
		Status:      LedgerStatusCompleted,
		ReferenceID: refundKey,
	}
}

func XuClawbackEntry(sellerID, refundKey string, amount int64) LedgerEntry {
	return LedgerEntry{
		SellerID:    sellerID,
		Type:        LedgerTypeXuClawback,
		Amount:      -amount,
		Status:      LedgerStatusCompleted,
		ReferenceID: refundKey,
	}
}

func (r Refund) partEntries(sellerID string) []LedgerEntry {
	var out []LedgerEntry
	if r.Amount > 0 {
		out = append(out, RefundDeduction(sellerID, r.ID, r.Amount))
	}
	if r.XuAmount > 0 {
		out = append(out, XuClawbackEntry(sellerID, r.ID, r.XuAmount))
	}
	return out
}

// RefundSums is what the earlier refunds of a payment applied and took back.
type RefundSums struct{ Value, Direct, Commission, Voucher int64 }

// refundTargets is what must have gone back once r is applied. refunded includes r, direct is the part of it that payment decided itself.
func refundTargets(t PaymentTransaction, credit, commission, refunded, direct int64, r Refund) (commissionBack, voucherBack int64) {
	value := t.Value()
	share := credit - value
	switch {
	case refunded >= value && (r.Undo == nil || r.Undo.GoodsPaid > 0 || r.Undo.AllGoods || min(direct, refunded-r.Undo.ValueUndone) > 0):
		return commission, share
	case r.Undo == nil:
		return undocalc.Share(commission, refunded, value), undocalc.Share(share, refunded, value)
	case r.Undo.GoodsPaid == 0:
		if !r.Undo.AllGoods {
			commission = 0
		}
		return commission, min(r.Undo.VoucherUndone, share)
	}
	goods, voucher := r.Undo.GoodsUndone, r.Undo.VoucherUndone
	if unseen := min(direct, refunded-r.Undo.ValueUndone); unseen > 0 {
		goods = min(r.Undo.GoodsPaid, goods+unseen)
		voucher = max(voucher, undocalc.Share(share, goods, r.Undo.GoodsPaid))
	}
	return undocalc.Share(commission, goods, r.Undo.GoodsPaid), min(voucher, share)
}

func RefundEntries(t PaymentTransaction, credit LedgerEntry, commission int64, sofar RefundSums, r Refund) ([]LedgerEntry, RefundSums) {
	sofar.Value += r.Value()
	if r.Source == RefundSourceSellerOrAdmin && r.Undo == nil {
		sofar.Direct += r.Value()
	}
	commissionBack, voucherBack := refundTargets(t, credit.Amount, commission, sofar.Value, sofar.Direct, r)
	out := r.partEntries(credit.SellerID)
	if d := commissionBack - sofar.Commission; d > 0 {
		out = append(out, ReversalEntry(credit.SellerID, r.ID, d))
		sofar.Commission = commissionBack
	}
	if d := voucherBack - sofar.Voucher; d > 0 {
		out = append(out, ClawbackEntry(credit.SellerID, r.ID, d))
		sofar.Voucher = voucherBack
	}
	return out, sofar
}
