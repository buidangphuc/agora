// Package refundsplit divides the refunds of an order over the parts it was paid with.
package refundsplit

import "math/big"

// Share is the portion of part that belongs to refunded out of value, rounded down. It is the whole
// part when value is 0 or refunded reaches it.
func Share(part, refunded, value int64) int64 {
	switch {
	case part <= 0:
		return 0
	case value <= 0 || refunded >= value:
		return part
	case refunded <= 0:
		return 0
	}
	n := new(big.Int).Mul(big.NewInt(part), big.NewInt(refunded))
	return n.Div(n, big.NewInt(value)).Int64()
}

// Split gives the money and the xu of a refund of amount, after refunds of before in total, of an
// order paid with money and xu. The refunds up to the full value sum exactly to money and xu.
func Split(money, xu, before, amount int64) (moneyPart, xuPart int64) {
	value := money + xu
	xuPart = Share(xu, before+amount, value) - Share(xu, before, value)
	return amount - xuPart, xuPart
}
