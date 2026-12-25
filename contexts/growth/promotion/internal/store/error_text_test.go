package store_test

import (
	"context"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

// PRO-24
func TestAFailedLookUpNamesNoUserAndNoVoucherCode(t *testing.T) {
	pool := newTestPool(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	const seller, code = "6f9619ff-8b86-4d01-b42d-00cf4fc964ff", "WELCOME-7F3A91"
	for name, c := range map[string]struct {
		secret string
		call   func() error
	}{
		"subscription of a seller": {seller, func() error {
			_, err := store.NewPostgresSubscriptionRepository(pool).GetActiveSubscriptionBySeller(ctx, seller)
			return err
		}},
		"voucher by code": {code, func() error {
			_, err := store.NewPostgresVoucherRepository(pool).GetByCode(ctx, code)
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			err := c.call()
			if err == nil {
				t.Fatal("the look-up succeeded, want an error")
			}
			if strings.Contains(err.Error(), c.secret) {
				t.Errorf("the error goes to the log and names %q: %v", c.secret, err)
			}
		})
	}
}
