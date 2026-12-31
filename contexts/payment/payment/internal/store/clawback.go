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
type RefundSums struct {
	Value, Commission, Voucher int64
	AllGoods                   bool
}

// Note keeps what a refund says about the order, also when the refund books no entry.
func (s *RefundSums) Note(r Refund) {
	s.AllGoods = s.AllGoods || (r.Undo != nil && r.Undo.AllGoods)
}

// refundTargets is what must have gone back once r is applied. refunded includes r, allGoods tells whether r or an earlier undo undid all goods.
func refundTargets(t PaymentTransaction, credit, commission, refunded int64, allGoods bool, r Refund) (commissionBack, voucherBack int64) {
	value := t.Value()
	share := credit - value
	switch {
	case r.Undo == nil || (refunded >= value && (r.Undo.GoodsPaid > 0 || allGoods)):
		return commission, share
	case r.Undo.GoodsPaid == 0:
		if !r.Undo.AllGoods {
			commission = 0
		}
		return commission, min(r.Undo.VoucherUndone, share)
	}
	goodsPaid := r.Undo.GoodsPaid
	return undocalc.Share(commission, r.Undo.GoodsUndone, goodsPaid), min(r.Undo.VoucherUndone, share)
}

func RefundEntries(t PaymentTransaction, credit LedgerEntry, commission int64, sofar RefundSums, r Refund) ([]LedgerEntry, RefundSums) {
	sofar.Value += r.Value()
	sofar.Note(r)
	commissionBack, voucherBack := refundTargets(t, credit.Amount, commission, sofar.Value, sofar.AllGoods, r)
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
