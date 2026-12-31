package settlement_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type sale struct{ money, xu, platform int64 }

func (s sale) goods() int64 { return s.money + s.xu + s.platform }

var sales = map[string]sale{
	"money":                      {money: 100000},
	"mixed":                      {money: 60000, xu: 40000},
	"xu":                         {xu: 100000},
	"money and a voucher":        {money: 90000, platform: 10000},
	"mixed and a voucher":        {money: 53001, xu: 36998, platform: 10001},
	"xu and a voucher":           {xu: 90000, platform: 10000},
	"a voucher that pays it all": {platform: 100000},
}

func (r xuRig) open(id string, s sale) {
	r.t.Helper()
	if s.money > 0 {
		if _, err := r.payments.CreateTransaction(context.Background(), store.PaymentTransaction{OrderID: id, BuyerID: "buyer", Amount: s.money, XuAmount: s.xu}); err != nil {
			r.t.Fatal(err)
		}
		return
	}
	r.handle(placedRecord(r.t, id, notNeeded, 0, s.xu))
}

func (r xuRig) pay(id string) {
	r.t.Helper()
	tx := r.paymentOf(id)
	if tx.Status != store.PaymentStatusPending {
		return
	}
	if _, err := r.payments.UpdateTransactionStatus(context.Background(), tx.ID, store.PaymentStatusPaid, "MOCK"); err != nil {
		r.t.Fatal(err)
	}
	r.receive(r.t, tx)
}

func (r xuRig) credit(id string, s sale) rec {
	return paidBreakdownRecord(r.t, id, s.money, goods(s.goods(), 0, s.platform), "seller-"+id)
}

// part is an undo of amount of the value of a sale after before of it was undone.
func (r xuRig) part(kind orderv1.UndoKind, channel orderv1.UndoChannel, id, returnID string, s sale, before, amount int64) rec {
	r.t.Helper()
	value := s.money + s.xu
	xu := undocalc.Share(s.xu, before+amount, value) - undocalc.Share(s.xu, before, value)
	voucher := undocalc.Share(s.platform, before+amount, value) - undocalc.Share(s.platform, before, value)
	return undoOf(r.t, kind, channel, &orderv1.UndoDecided{
		OrderId: id, ReturnId: returnID, SellerId: "seller-" + id, BeforeValue: before, OrderValue: value, Value: amount, GoodsValue: amount,
		Money: amount - xu, Xu: xu, PlatformVoucher: voucher, PlatformVoucherGoods: voucher, AskedValue: amount, GoodsPaid: value,
		GoodsUndone: before + amount, PlatformVoucherUndone: undocalc.Share(s.platform, before+amount, value),
		AllGoodsUndone: before+amount == value,
	})
}

func (r xuRig) returned(id, returnID string, s sale, before, amount int64) rec {
	return r.part(orderv1.UndoKind_UNDO_KIND_RETURN, orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER, id, returnID, s, before, amount)
}

func (r xuRig) cancelled(id string, channel orderv1.UndoChannel, s sale, before int64) rec {
	return r.part(orderv1.UndoKind_UNDO_KIND_CANCEL, channel, id, "", s, before, s.money+s.xu-before)
}

func (r xuRig) directly(id string, amount int64) {
	r.t.Helper()
	if _, err := storetest.Decided(context.Background(), r.svc, r.paymentOf(id).ID, "direct-"+id, amount); err != nil {
		r.t.Fatal(err)
	}
}

func (r xuRig) net(seller string) int64 {
	r.t.Helper()
	n, err := r.ledger.Balance(context.Background(), seller)
	if err != nil {
		r.t.Fatal(err)
	}
	return n
}

func TestAFullRefundLeavesTheSellerNothing(t *testing.T) {
	for name, s := range sales {
		for order, refundsFirst := range map[string]bool{"credit first": false, "refunds first": true} {
			if s.money+s.xu == 0 {
				continue
			}
			t.Run(name+", "+order, func(t *testing.T) {
				r := newXuRig(t)
				r.open("o", s)
				r.pay("o")
				credit := r.credit("o", s)
				first, second := r.returned("o", "r1", s, 0, 33333), r.returned("o", "r2", s, 33333, s.money+s.xu-33333)
				if refundsFirst {
					r.handle(first, second, credit, first, credit)
				} else {
					r.handle(credit, first, second, first, credit)
				}
				want := map[string]int64{store.LedgerTypeOrderSettlement: s.goods(), store.LedgerTypeCommission: -5000, store.LedgerTypeCommissionReversal: 5000}
				for typ, part := range map[string]int64{store.LedgerTypeRefundDeduction: s.money, store.LedgerTypeXuClawback: s.xu, store.LedgerTypePlatformVoucherClawback: s.platform} {
					if part > 0 {
						want[typ] = -part
					}
				}
				r.wantSums("seller-o", want)
			})
		}
	}
}

func TestARefundedXuSaleIsNotHeld(t *testing.T) {
	r := newXuRig(t)
	s := sales["mixed"]
	r.open("o", s)
	r.pay("o")
	r.handle(r.credit("o", s), r.returned("o", "r1", s, 0, 50000))
	held := func() int64 {
		funds, err := r.ledger.SellerFunds(context.Background(), []string{"seller-o"})
		if err != nil {
			t.Fatal(err)
		}
		return funds["seller-o"].Held
	}
	if got := held(); got != 47500 {
		t.Errorf("held after half of it is refunded = %d, want 47500", got)
	}
	r.handle(r.returned("o", "r2", s, 50000, 50000))
	if got := held(); got != 0 {
		t.Errorf("held after the full refund = %d, want 0", got)
	}
}

func TestEveryOnlineEndingGivesBothPartsBack(t *testing.T) {
	endings := map[string]func(r xuRig, id string, s sale){
		"cancelled before the settle": func(r xuRig, id string, s sale) {
			r.pay(id)
			r.handle(r.cancelled(id, byNothing, s, 0))
		},
		"cancelled after the settle": func(r xuRig, id string, s sale) {
			r.pay(id)
			r.handle(r.credit(id, s), r.cancelled(id, byProvider, s, 0))
		},
		"two returns": func(r xuRig, id string, s sale) {
			r.pay(id)
			r.handle(r.credit(id, s), r.returned(id, "r1-"+id, s, 0, 12345), r.returned(id, "r2-"+id, s, 12345, s.money+s.xu-12345))
		},
		"a direct refund and a cancel": func(r xuRig, id string, s sale) {
			r.pay(id)
			r.handle(r.credit(id, s))
			r.directly(id, 54321)
			r.handle(r.cancelled(id, byProvider, s, 54321))
		},
	}
	r := newXuRig(t)
	n := 0
	for ending, end := range endings {
		for name, s := range sales {
			if s.money+s.xu == 0 {
				continue
			}
			n++
			id := fmt.Sprintf("o%d", n)
			r.open(id, s)
			end(r, id, s)
			got := r.paymentOf(id)
			if got.Status != store.PaymentStatusRefunded || got.RefundedAmount != s.money || got.RefundedXu != s.xu {
				t.Errorf("%s, %s: %d dong and %d xu are back, status %d, want %d, %d and REFUNDED", name, ending, got.RefundedAmount, got.RefundedXu, got.Status, s.money, s.xu)
			}
			if sum := r.count(`SELECT COALESCE(sum(xu), 0) FROM payment_undos WHERE payment_id = $1 AND state = 'booked'`, got.ID); int64(sum) != s.xu {
				t.Errorf("%s, %s: the refunds sum to %d xu, want %d", name, ending, sum, s.xu)
			}
			if net := r.net("seller-" + id); net != 0 {
				t.Errorf("%s, %s: the seller keeps %d, want 0", name, ending, net)
			}
		}
	}
	id := "unpaid"
	r.open(id, sales["mixed"])
	r.handle(r.cancelled(id, byNothing, sales["mixed"], 0))
	if got := r.paymentOf(id); got.Status != store.PaymentStatusCancelled || got.RefundedXu != 0 {
		t.Errorf("an unpaid order: %+v, want a cancelled payment without a refund", got)
	}
}
