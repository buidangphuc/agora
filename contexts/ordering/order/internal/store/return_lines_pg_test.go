package store_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func TestAUnitCannotBeReturnedTwice(t *testing.T) {
	t.Skip("task 3.2 of returns-name-their-lines: a claim cannot name a line")

	const unit = int64(100000)
	for name, askers := range map[string]int{"one after the other": 2, "eight at once": 8} {
		t.Run(name, func(t *testing.T) {
			r := newUndoRig(t)
			o := r.order(true, func(in *store.Order) {
				in.TotalAmount, in.XuAmount, in.ShippingFee, in.DiscountAmount, in.PlatformDiscountAmount = 2*unit, 0, 0, 0, 0
				in.Items = []store.OrderItem{
					{ListingID: "first", Quantity: 1, UnitPrice: unit},
					{ListingID: "second", Quantity: 1, UnitPrice: unit},
				}
			})
			shipped(t.Context(), t, r.orders, o)
			deliver(t, r.orders, o.ID)
			claimTheFirstUnit := func(ctx context.Context) error {
				_, err := r.returns.CreateReturnCapped(ctx, store.OrderReturn{
					OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "r", RefundAmount: unit,
				}, time.Now())
				return err
			}

			errs := make([]error, askers)
			if name == "eight at once" {
				var wg sync.WaitGroup
				for i := range errs {
					wg.Go(func() { errs[i] = claimTheFirstUnit(t.Context()) })
				}
				wg.Wait()
			} else {
				for i := range errs {
					errs[i] = claimTheFirstUnit(t.Context())
				}
			}

			accepted := 0
			for _, err := range errs {
				if err == nil {
					accepted++
				}
			}
			if accepted != 1 {
				t.Errorf("claims of the one unit accepted = %d, want 1", accepted)
			}
		})
	}
}
