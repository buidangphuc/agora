package order

import (
	"crypto/rand"
	"fmt"
	"io"
	"math/big"
)

const parcelCodeNumbers = 1_000_000_000

func NewParcelCode(random io.Reader) (string, error) {
	n, err := rand.Int(random, big.NewInt(parcelCodeNumbers))
	if err != nil {
		return "", fmt.Errorf("parcel code: %w", err)
	}
	digits := fmt.Sprintf("%09d", n.Int64())
	return "CC" + digits + string(luhnDigit(digits)), nil
}

func luhnDigit(digits string) byte {
	sum := 0
	for i := range len(digits) {
		d := int(digits[len(digits)-1-i] - '0')
		if i%2 == 0 {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return byte('0' + (10-sum%10)%10)
}
