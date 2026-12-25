package store

func walletDebt(balance int64) int64 { return max(0, -balance) }
