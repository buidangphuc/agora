package books_test

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"
)

func TestAnyOrderThatIsUndoneEndsAtZero(t *testing.T) {
	for seed := range uint64(5000) {
		runOrder(t, seed)
		if t.Failed() {
			t.Fatalf("seed %d", seed)
		}
	}
}

func runOrder(t *testing.T, seed uint64) {
	rng := rand.New(rand.NewPCG(seed, 11))
	upTo := func(n int64) int64 {
		if n <= 0 {
			return 0
		}
		return rng.Int64N(n + 1)
	}
	var lines []undocalc.Line
	var goods int64
	for range 1 + rng.IntN(3) {
		l := undocalc.Line{Quantity: 1 + rng.Int64N(3), Net: 1000 + rng.Int64N(300000)}
		lines, goods = append(lines, l), goods+l.Net
	}
	shop, fee := upTo(goods/5), upTo(50000)
	voucher := upTo(goods - shop)
	switch rng.IntN(6) {
	case 0:
		voucher = goods - shop
	case 1:
		voucher = goods - shop + fee
	}
	value := goods - shop + fee - voucher
	xu := upTo(value)
	cash := rng.IntN(3) == 0
	rate := int32(upTo(3000))
	var commission int64
	if !cash {
		commission = books.CommissionAmount(goods-shop, int64(rate))
	}
	calc, err := undocalc.New(undocalc.Sale{Lines: lines, ShopDiscount: shop, ShippingFee: fee, PlatformVoucher: voucher, Xu: xu, Commission: commission})
	if err != nil {
		t.Fatal(err)
	}

	var batches []books.Batch
	add := func(b books.Batch, ok bool) {
		if ok {
			batches = append(batches, b)
		}
	}
	add(books.Sale{OrderID: "o", SellerID: "s", Money: value - xu, Xu: xu, Voucher: voucher, Commission: commission, RateBps: rate, Cash: cash}.Batch())

	channel := byProvider
	if cash {
		channel = inCash
	}
	var done undocalc.Done
	var compensated int64
	steps := rng.IntN(5)
	for i := 0; i <= steps; i++ {
		cancel := i == steps
		ask := undocalc.Ask{Cancel: cancel}
		kind, bearer := undoCancel, bySeller
		if !cancel {
			ask.FreeGoods, ask.Shipping = upTo(calc.GoodsPaid()-done.Goods), 0
			if rng.IntN(3) == 0 {
				ask.Shipping = upTo(calc.ShippingPaid() - done.Shipping)
			}
			kind = undoReturn
			if rng.IntN(2) == 0 {
				kind = undoGood
				if rng.IntN(2) == 0 {
					bearer = byAgora
				}
			}
		}
		before := done
		parts, next, err := calc.Decide(done, ask)
		if err != nil {
			t.Fatal(err)
		}
		done = next
		u := books.Undo{
			ID: fmt.Sprintf("rpc:%d", i), OrderID: "o", SellerID: "s", Kind: kind, Channel: channel, BorneBy: bearer,
			Before: before.Goods + before.Shipping, OrderValue: value,
			Goods: parts.Goods, Shipping: parts.Shipping, Money: parts.Money, Xu: parts.Xu, Voucher: parts.Voucher, VoucherGoods: parts.GoodsVoucher,
			GoodsPaid: calc.GoodsPaid(), GoodsUndone: done.Goods, AllGoodsUndone: cancel,
		}
		if got := u.CommissionBack(commission); got != parts.Commission {
			t.Errorf("undo %d: commission back %d, the calculation says %d", i, got, parts.Commission)
		}
		b, ok := u.Batch(commission)
		add(b, ok)
		var net int64
		for _, l := range b.Lines {
			if l.Account == books.Seller {
				net = l.Amount
			}
		}
		if ok && net > 0 {
			t.Errorf("undo %d gives the seller %d", i, net)
		}
		if bearer == byAgora {
			add(u.Compensation(-net))
			compensated += -net
			if cash {
				add(u.CompensationCash())
				compensated += u.Money
			}
		}
		if u.EndsOrder() {
			add(u.CompensationBack(compensated))
			compensated = 0
		}
	}

	rng.Shuffle(len(batches), func(i, j int) { batches[i], batches[j] = batches[j], batches[i] })
	total := map[books.Account]int64{}
	for _, b := range batches {
		var sum int64
		for _, l := range b.Lines {
			sum += l.Amount
			total[l.Account] += l.Amount
		}
		if sum != 0 {
			t.Errorf("%s sums to %d", b.ID, sum)
		}
	}
	for account, v := range total {
		if v != 0 {
			t.Errorf("%s ends at %d", account, v)
		}
	}
}
