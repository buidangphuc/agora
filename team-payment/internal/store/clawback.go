package store

const LedgerTypePlatformVoucherClawback = "PLATFORM_VOUCHER_CLAWBACK"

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
