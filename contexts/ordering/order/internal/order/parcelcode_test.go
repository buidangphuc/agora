package order_test

import (
	"bytes"
	"crypto/rand"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
)

func TestParcelCodeIsCCNineRandomDigitsAndALuhnDigit(t *testing.T) {
	cases := []struct {
		name   string
		random []byte
		want   string
	}{
		{"lowest number", []byte{0x00, 0x00, 0x00, 0x00}, "CC0000000000"},
		{"leading zeros are kept", []byte{0x00, 0x00, 0x00, 0x2a}, "CC0000000422"},
		{"every digit differs", []byte{0x07, 0x5b, 0xcd, 0x15}, "CC1234567897"},
		{"highest number", []byte{0x3b, 0x9a, 0xc9, 0xff}, "CC9999999999"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := order.NewParcelCode(bytes.NewReader(c.random))
			require.NoError(t, err)
			assert.Equal(t, c.want, got)
		})
	}
}

func TestParcelCodeFromTheSystemRandomSourcePassesTheLuhnCheck(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		code, err := order.NewParcelCode(rand.Reader)
		require.NoError(t, err)
		require.Regexp(t, `^CC[0-9]{10}$`, code)
		sum := 0
		for i := 0; i < 10; i++ {
			d := int(code[len(code)-1-i] - '0')
			if i%2 == 1 {
				d *= 2
				if d > 9 {
					d -= 9
				}
			}
			sum += d
		}
		assert.Zero(t, sum%10, code)
		seen[code] = true
	}
	assert.Greater(t, len(seen), 190)
}

func TestParcelCodeFailsWhenTheRandomSourceFails(t *testing.T) {
	code, err := order.NewParcelCode(bytes.NewReader(nil))
	require.Error(t, err)
	assert.Empty(t, code)
}
