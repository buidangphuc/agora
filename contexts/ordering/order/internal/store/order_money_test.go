package store_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func TestPagingLosesNoOrderWithAnEqualTime(t *testing.T) {
	r := newSalesRig(t)
	at := time.Now().Truncate(time.Microsecond)
	var want []string
	for range 5 {
		o := r.newOrder(line{"L", 1})
		want = append(want, o.ID)
	}
	if _, err := r.pool.Exec(r.ctx, `UPDATE orders SET updated_at = $1 WHERE true`, at); err != nil {
		t.Fatal(err)
	}
	outside := r.newOrder(line{"L", 1})
	if _, err := r.pool.Exec(r.ctx, `UPDATE orders SET updated_at = $2 WHERE id = $1`, outside.ID, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	var got []string
	var after store.OrderMoneyCursor
	for range 4 {
		page, err := r.orders.ListOrderMoney(r.ctx, at, at.Add(time.Minute), after, 2)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			break
		}
		for _, m := range page {
			got = append(got, m.OrderID)
		}
		after = page[len(page)-1].Cursor()
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("orders = %v, want each of %v once", got, want)
	}
}

func TestOrderMoneyHasThePartsThatPaymentCompares(t *testing.T) {
	r := newSalesRig(t)
	o, err := r.orders.CreateOrder(r.ctx, store.Order{
		BuyerID: "b", SellerID: "s", PaymentMethod: 2, Currency: "VND",
		TotalAmount: 700, XuAmount: 100, ItemsSubtotal: 1000, DiscountAmount: 230, PlatformDiscountAmount: 150, ShippingFee: 30,
		Items: []store.OrderItem{{ListingID: "L", Quantity: 1, UnitPrice: 1000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, status := range []store.ReturnStatus{store.ReturnStatusRefunded, store.ReturnStatusPending} {
		if _, err := r.pool.Exec(r.ctx, `INSERT INTO order_returns (id, order_id, buyer_id, seller_id, reason, refund_amount, status)
			VALUES ($1, $2, 'b', 's', '', $3, $4)`, fmt.Sprintf("ret%d", i), o.ID, 50+i, int32(status)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := r.orders.OrderMoneyByIDs(r.ctx, []string{o.ID, "unknown"})
	if err != nil || len(got) != 1 {
		t.Fatalf("money = %v, %v; want one order", got, err)
	}
	m := got[0]
	if m.OrderID != o.ID || m.Status != store.OrderStatusPending || m.PaymentMethod != 2 || m.SellerID != "s" ||
		m.TotalAmount != 700 || m.XuAmount != 100 || m.ItemsSubtotal != 1000 || m.ShopDiscount != 80 || m.PlatformDiscount != 150 {
		t.Errorf("money = %+v", m)
	}
	if want := []store.RefundedReturn{{ID: "ret0", Amount: 50}}; !slices.Equal(m.RefundedReturns, want) {
		t.Errorf("returns = %v, want %v", m.RefundedReturns, want)
	}
}
