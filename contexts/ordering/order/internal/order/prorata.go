package order

import "math/big"

func proRata(total, part, whole int64) int64 {
	n := new(big.Int).Mul(big.NewInt(total), big.NewInt(part))
	return n.Quo(n, big.NewInt(whole)).Int64()
}
