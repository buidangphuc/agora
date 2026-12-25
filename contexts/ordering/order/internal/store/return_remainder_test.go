package store_test

import (
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func TestReturnRemainderIsNeverExceededOrNegative(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		requested, total, taken int64
		want                    int64
		err                     error
	}{
		{"exactly the remainder", 200000, 500000, 300000, 200000, nil},
		{"one above the remainder", 200001, 500000, 300000, 0, store.ErrReturnExceedsRemainder},
		{"part of the remainder", 1, 500000, 300000, 1, nil},
		{"no amount", 0, 500000, 300000, 200000, nil},
		{"negative amount", -5, 500000, 300000, 200000, nil},
		{"no amount with nothing left", 0, 500000, 500000, 0, store.ErrNoReturnableRemainder},
		{"an amount with nothing left", 1, 500000, 500000, 0, store.ErrReturnExceedsRemainder},
		{"no amount when too much was taken", 0, 500000, 600000, 0, store.ErrNoReturnableRemainder},
		{"an amount when too much was taken", 1, 500000, 600000, 0, store.ErrReturnExceedsRemainder},
		{"free order", 0, 0, 0, 0, store.ErrNoReturnableRemainder},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := store.ReturnRemainder(tc.requested, tc.total, tc.taken)
			if got != tc.want || !errors.Is(err, tc.err) {
				t.Fatalf("ReturnRemainder(%d, %d, %d) = %d, %v; want %d, %v",
					tc.requested, tc.total, tc.taken, got, err, tc.want, tc.err)
			}
		})
	}
}
