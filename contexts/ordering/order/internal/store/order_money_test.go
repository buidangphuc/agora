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
	for _, ret := range []struct {
		id, channel string
		value       int64
		xu, voucher int64
		status      store.ReturnStatus
		decided     bool
	}{
		{"ret0", "provider", 50, 0, 0, store.ReturnStatusRefundDecided, true},
		{"ret1", "", 51, 0, 0, store.ReturnStatusPending, false},
		{"valued", "seller_cash", 100, 20, 15, store.ReturnStatusRefundDecided, true},
	} {
		if _, err := r.pool.Exec(r.ctx, `INSERT INTO order_returns (id, order_id, buyer_id, seller_id, reason, refund_amount, goods_amount, status)
			VALUES ($1, $2, 'b', 's', '', $3, $3, $4)`, ret.id, o.ID, ret.value+7, int32(ret.status)); err != nil {
			t.Fatal(err)
		}
		if !ret.decided {
			continue
		}
		if _, err := r.pool.Exec(r.ctx, `INSERT INTO order_undos (id, order_id, seq, kind, return_id, actor, channel, before_value, value, goods_value,
				shipping_value, money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at)
			VALUES ('return:' || $1::text, $2, (SELECT count(*) + 1 FROM order_undos), 'return', $1::text, 'seller', $3, 0, $4, $4, 0, $4::bigint - $5::bigint, $5, $6, false, 'nothing_to_send', now(), now())`,
			ret.id, o.ID, ret.channel, ret.value, ret.xu, ret.voucher); err != nil {
			t.Fatal(err)
		}
	}
	got, err := r.orders.OrderMoneyByIDs(r.ctx, []string{o.ID, "unknown"})
	if err != nil || len(got) != 1 {
		t.Fatalf("money = %v, %v; want one order", got, err)
	}
	m := got[0]
	if m.OrderID != o.ID || m.Status != store.OrderStatusPending || m.PaymentMethod != 2 || m.SellerID != "s" ||
		m.TotalAmount != 700 || m.XuAmount != 100 || m.ItemsSubtotal != 1000 || m.ShopDiscount != 80 || m.PlatformDiscount != 150 || m.PaidOnline {
		t.Errorf("money = %+v", m)
	}
	if want := []store.RefundedReturn{{ID: "ret0", UndoID: "return:ret0", Amount: 50}}; !slices.Equal(m.RefundedReturns, want) {
		t.Errorf("returns = %v, want %v", m.RefundedReturns, want)
	}
	if want := []store.ValuedReturn{{ID: "valued", Xu: 20, Voucher: 15}}; !slices.Equal(m.ValuedReturns, want) {
		t.Errorf("valued returns = %v, want %v", m.ValuedReturns, want)
	}
	if _, err := r.pool.Exec(r.ctx, `UPDATE orders SET paid_at = now() WHERE id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}
	if got, err = r.orders.OrderMoneyByIDs(r.ctx, []string{o.ID}); err != nil || !got[0].PaidOnline {
		t.Errorf("a paid order = %+v, %v; want it paid online", got, err)
	}
}

func TestARefundedReturnNamesItsUndo(t *testing.T) {
	r := newSalesRig(t)
	o := r.newOrder(line{"L", 1})
	for i, id := range []string{"ret-a", "ret-b"} {
		if _, err := r.pool.Exec(r.ctx, `INSERT INTO order_returns (id, order_id, buyer_id, seller_id, reason, refund_amount, goods_amount, status)
			VALUES ($1, $2, 'b', 's', '', 5, 5, $3)`, id, o.ID, int32(store.ReturnStatusRefundDecided)); err != nil {
			t.Fatal(err)
		}
		if _, err := r.pool.Exec(r.ctx, `INSERT INTO order_undos (id, order_id, seq, kind, return_id, actor, channel, before_value, value, goods_value,
				shipping_value, money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at)
			VALUES ('return:' || $1::text, $2, $3, 'return', $1::text, 'seller', 'provider', 0, 5, 5, 0, 5, 0, 0, false, 'to_send', now(), now())`,
			id, o.ID, i+1); err != nil {
			t.Fatal(err)
		}
	}
	got, err := r.orders.OrderMoneyByIDs(r.ctx, []string{o.ID})
	if err != nil || len(got) != 1 {
		t.Fatalf("money = %v, %v; want one order", got, err)
	}
	want := []store.RefundedReturn{{ID: "ret-a", UndoID: "return:ret-a", Amount: 5}, {ID: "ret-b", UndoID: "return:ret-b", Amount: 5}}
	if !slices.Equal(got[0].RefundedReturns, want) {
		t.Errorf("returns = %v, want %v", got[0].RefundedReturns, want)
	}
}

func TestAReturnBringsItsOrderIntoThePeriod(t *testing.T) {
	r := newSalesRig(t)
	now := time.Now().Truncate(time.Microsecond)
	old, both := r.newOrder(line{"L", 1}), r.newOrder(line{"L", 1})
	for _, o := range []store.Order{old, both} {
		for i := range 2 {
			if _, err := r.pool.Exec(r.ctx, `INSERT INTO order_returns (id, order_id, buyer_id, seller_id, reason, refund_amount, goods_amount, status, updated_at)
				VALUES ($1, $2, 'b', 's', '', 5, 5, 6, $3)`, fmt.Sprintf("%s-%d", o.ID, i), o.ID, now.Add(time.Duration(i)*time.Second)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := r.pool.Exec(r.ctx, `UPDATE orders SET updated_at = $2 WHERE id = $1`, old.ID, now.Add(-240*time.Hour)); err != nil {
		t.Fatal(err)
	}
	var got []string
	var after store.OrderMoneyCursor
	for {
		page, err := r.orders.ListOrderMoney(r.ctx, now.Add(-time.Hour), now.Add(time.Hour), after, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			break
		}
		got = append(got, page[0].OrderID)
		after = page[0].Cursor()
	}
	want := []string{old.ID, both.ID}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("orders = %v, want %v once each", got, want)
	}
}

func TestOrderMoneyListsTheGoodwillRefunds(t *testing.T) {
	r := newUndoRig(t)
	paid := r.order(true)
	r.ship(paid)
	online := r.mustGoodwill(paid.ID, uid("g"), 20000, 0)
	cash := r.codCompleted()
	claim := r.mustGoodwill(cash.ID, uid("g"), 20000, 0)

	got, err := r.orders.OrderMoneyByIDs(t.Context(), []string{paid.ID, cash.ID})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]store.OrderMoney{}
	for _, m := range got {
		by[m.OrderID] = m
	}
	wantRefunded := []store.RefundedReturn{{UndoID: online.ID, Amount: online.Value}}
	if !slices.Equal(by[paid.ID].RefundedReturns, wantRefunded) || len(by[paid.ID].ValuedReturns) != 0 {
		t.Fatalf("online = %+v", by[paid.ID])
	}
	wantValued := []store.ValuedReturn{{ID: claim.ReturnID, Xu: claim.Xu, Voucher: claim.Voucher}}
	if !slices.Equal(by[cash.ID].ValuedReturns, wantValued) || len(by[cash.ID].RefundedReturns) != 0 {
		t.Fatalf("cash = %+v", by[cash.ID])
	}
}
