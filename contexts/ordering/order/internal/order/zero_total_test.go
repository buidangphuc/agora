package order_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func TestAnOrderOfZeroNeedsNoPaymentAndItsSiblingKeepsTheMethod(t *testing.T) {
	const (
		cod       = int32(paymentv1.PaymentMethod_PAYMENT_METHOD_COD)
		momo      = int32(paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO)
		notNeeded = int32(paymentv1.PaymentMethod_PAYMENT_METHOD_NOT_NEEDED)
	)
	for name, tc := range map[string]struct {
		chosen  int32
		xu      int64
		methods [2]int32
		due     [2]bool
	}{
		"cash on delivery, all xu":  {cod, twoSellerTotal, [2]int32{notNeeded, notNeeded}, [2]bool{true, true}},
		"online, all xu":            {momo, twoSellerTotal, [2]int32{notNeeded, notNeeded}, [2]bool{true, true}},
		"cash on delivery, some xu": {cod, 1000, [2]int32{cod, cod}, [2]bool{false, false}},
		"online, some xu":           {momo, 1000, [2]int32{momo, momo}, [2]bool{true, true}},
	} {
		t.Run(name, func(t *testing.T) {
			r := twoSellerRig(t, 5, order.WithXuClient(newXuBank(twoSellerTotal)), order.WithPaymentDeadline(time.Hour))
			placed, err := r.svc.CreateOrdersFromCart(context.Background(), "buyer_1", addr(), nil, tc.chosen, "", order.WithXu(tc.xu, nil))
			if err != nil || len(placed) != 2 {
				t.Fatalf("%d orders, %v", len(placed), err)
			}
			for i, o := range placed {
				if o.PaymentMethod != tc.methods[i] || (o.PaymentDueAt != nil) != tc.due[i] {
					t.Errorf("order %d of %d dong: method %d, due %v, want %d and a deadline: %v", i, o.TotalAmount, o.PaymentMethod, o.PaymentDueAt, tc.methods[i], tc.due[i])
				}
			}
		})
	}
	catalog := msCatalog()
	catalog["SHOPA"] = msVoucher{scope: promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP, sellerID: "sa", discount: 22000}
	r := twoSellerRig(t, 5, order.WithPromotionClient(newMsPromo(catalog)), order.WithPaymentDeadline(time.Hour))
	placed, err := r.svc.CreateOrdersFromCart(context.Background(), "buyer_1", addr(), nil, cod, "",
		order.WithVouchers([]*orderv1.ShopVoucher{{SellerId: "sa", Code: "SHOPA"}}, ""))
	if err != nil || len(placed) != 2 {
		t.Fatalf("%d orders, %v", len(placed), err)
	}
	for _, o := range placed {
		want, due := cod, false
		if o.SellerID == "sa" {
			want, due = notNeeded, true
		}
		if o.PaymentMethod != want || (o.PaymentDueAt != nil) != due {
			t.Errorf("%s of %d dong: method %d, due %v, want %d and a deadline: %v", o.SellerID, o.TotalAmount, o.PaymentMethod, o.PaymentDueAt, want, due)
		}
	}
}
