package store

const (
	LedgerTypePlatformVoucherClawback = "PLATFORM_VOUCHER_CLAWBACK"
	LedgerTypeXuClawback              = "XU_CLAWBACK"
)

func ClawbackTarget(share, refunded, paid int64) int64 {
	return ReversalTarget(share, refunded, paid)
}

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

func RefundEntries(t PaymentTransaction, credit LedgerEntry, commission, before int64, r Refund) []LedgerEntry {
	delta := func(part int64) int64 {
		if t.Value() == 0 {
			return part
		}
		return RefundedPart(part, before+r.Value(), t.Value()) - RefundedPart(part, before, t.Value())
	}
	out := r.partEntries(credit.SellerID)
	if d := delta(commission); d > 0 {
		out = append(out, ReversalEntry(credit.SellerID, r.ID, d))
	}
	if d := delta(credit.Amount - t.Value()); d > 0 {
		out = append(out, ClawbackEntry(credit.SellerID, r.ID, d))
	}
	return out
}
