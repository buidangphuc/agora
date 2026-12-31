package undocalc_test

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"
)

type vector struct {
	Name string `json:"name"`
	Sale struct {
		Lines []struct {
			Quantity int64 `json:"quantity"`
			Net      int64 `json:"net"`
		} `json:"lines"`
		ShopDiscount    int64 `json:"shop_discount"`
		ShippingFee     int64 `json:"shipping_fee"`
		PlatformVoucher int64 `json:"platform_voucher"`
		Xu              int64 `json:"xu"`
		Commission      int64 `json:"commission"`
	} `json:"sale"`
	Steps []struct {
		Ask struct {
			Cancel           bool    `json:"cancel"`
			Units            []int64 `json:"units"`
			FreeGoods        int64   `json:"free_goods"`
			Shipping         int64   `json:"shipping"`
			ShippingDue      bool    `json:"shipping_due"`
			ReservedGoods    int64   `json:"reserved_goods"`
			ReservedShipping int64   `json:"reserved_shipping"`
		} `json:"ask"`
		Want struct {
			Goods        int64 `json:"goods"`
			Shipping     int64 `json:"shipping"`
			Money        int64 `json:"money"`
			Xu           int64 `json:"xu"`
			Voucher      int64 `json:"voucher"`
			GoodsVoucher int64 `json:"goods_voucher"`
			Commission   int64 `json:"commission"`
		} `json:"want"`
	} `json:"steps"`
}

func TestVectors(t *testing.T) {
	raw, err := os.ReadFile("../../../../contracts/testdata/undo-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors []vector
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors) == 0 {
		t.Fatal("no vectors")
	}
	for _, v := range vectors {
		t.Run(v.Name, func(t *testing.T) {
			s := v.Sale
			sale := undocalc.Sale{ShopDiscount: s.ShopDiscount, ShippingFee: s.ShippingFee, PlatformVoucher: s.PlatformVoucher, Xu: s.Xu, Commission: s.Commission}
			for _, l := range s.Lines {
				sale.Lines = append(sale.Lines, undocalc.Line{Quantity: l.Quantity, Net: l.Net})
			}
			calc, err := undocalc.New(sale)
			if err != nil {
				t.Fatal(err)
			}
			var done undocalc.Done
			for i, step := range v.Steps {
				got, next, err := calc.Decide(done, undocalc.Ask(step.Ask))
				if err != nil {
					t.Fatalf("step %d: %v", i+1, err)
				}
				if want := undocalc.Parts(step.Want); got != want {
					t.Fatalf("step %d gives %+v, want %+v", i+1, got, want)
				}
				done = next
			}
		})
	}
}

func anySale(t *rapid.T) undocalc.Sale {
	var s undocalc.Sale
	var goods int64
	for range rapid.IntRange(1, 4).Draw(t, "lines") {
		l := undocalc.Line{
			Quantity: rapid.Int64Range(1, 5).Draw(t, "quantity"),
			Net:      rapid.OneOf(rapid.Int64Range(0, 10), rapid.Int64Range(0, 1<<50)).Draw(t, "net"),
		}
		goods += l.Net
		s.Lines = append(s.Lines, l)
	}
	s.ShopDiscount = rapid.Int64Range(0, goods).Draw(t, "shop discount")
	s.ShippingFee = rapid.OneOf(rapid.Just(int64(0)), rapid.Int64Range(0, 1<<40)).Draw(t, "shipping fee")
	goodsDue := goods - s.ShopDiscount
	due := goodsDue + s.ShippingFee
	s.PlatformVoucher = rapid.OneOf(rapid.Just(goodsDue), rapid.Just(due), rapid.Int64Range(0, due)).Draw(t, "voucher")
	s.Xu = rapid.Int64Range(0, due-s.PlatformVoucher).Draw(t, "xu")
	s.Commission = rapid.Int64Range(0, 1<<50).Draw(t, "commission")
	return s
}

func TestAnySeriesOfUndosClosesTheOrder(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := anySale(t)
		calc, err := undocalc.New(s)
		if err != nil {
			t.Fatalf("%+v: %v", s, err)
		}
		var goods int64
		for _, l := range s.Lines {
			goods += l.Net
		}
		money := goods + s.ShippingFee - s.ShopDiscount - s.PlatformVoucher - s.Xu
		var done undocalc.Done
		var sum undocalc.Parts
		for step, closed := 0, false; !closed; step++ {
			left := make([]int64, len(s.Lines))
			var unitsLeft int64
			for i, l := range s.Lines {
				left[i] = l.Quantity
				if done.Units != nil {
					left[i] -= done.Units[i]
				}
				unitsLeft += left[i]
			}
			ask := undocalc.Ask{
				ReservedGoods:    rapid.Int64Range(0, calc.GoodsPaid()).Draw(t, "reserved goods"),
				ReservedShipping: rapid.Int64Range(0, calc.ShippingPaid()).Draw(t, "reserved shipping"),
			}
			switch {
			case step > 30 || rapid.IntRange(0, 9).Draw(t, "cancel") == 0:
				ask.Cancel, closed = true, true
			case unitsLeft == 0:
				ask, closed = undocalc.Ask{FreeGoods: math.MaxInt64, ShippingDue: true}, true
			case rapid.Bool().Draw(t, "goodwill"):
				ask.FreeGoods = rapid.Int64Range(0, calc.GoodsPaid()).Draw(t, "free goods")
				ask.Shipping = rapid.Int64Range(0, calc.ShippingPaid()).Draw(t, "shipping")
			default:
				ask.Units = make([]int64, len(left))
				for i, n := range left {
					ask.Units[i] = rapid.Int64Range(0, n).Draw(t, "units")
				}
				ask.ShippingDue = rapid.Bool().Draw(t, "shipping due")
			}
			got, next, err := calc.Decide(done, ask)
			if err != nil {
				t.Fatalf("%+v after %+v: %v", ask, done, err)
			}
			for _, part := range []int64{got.Goods, got.Shipping, got.Money, got.Xu, got.Voucher, got.GoodsVoucher, got.Commission} {
				if part < 0 {
					t.Fatalf("%+v gives a negative part: %+v", ask, got)
				}
			}
			if !ask.Cancel && (got.Goods > max(0, calc.GoodsPaid()-done.Goods-ask.ReservedGoods) ||
				got.Shipping > max(0, calc.ShippingPaid()-done.Shipping-ask.ReservedShipping)) {
				t.Fatalf("%+v passes its cap: %+v after %+v", ask, got, done)
			}
			if next.Goods > calc.GoodsPaid() || next.Shipping > calc.ShippingPaid() {
				t.Fatalf("%+v passes the sale: %+v", ask, next)
			}
			done = next
			sum.Goods += got.Goods
			sum.Shipping += got.Shipping
			sum.Money += got.Money
			sum.Xu += got.Xu
			sum.Voucher += got.Voucher
			sum.GoodsVoucher += got.GoodsVoucher
			sum.Commission += got.Commission
			if undone := calc.Undone(done); undone != sum {
				t.Fatalf("undone is %+v, the undos give %+v after %+v", undone, sum, done)
			}
		}
		want := undocalc.Parts{
			Goods: calc.GoodsPaid(), Shipping: calc.ShippingPaid(), Money: money, Xu: s.Xu,
			Voucher: s.PlatformVoucher, GoodsVoucher: min(s.PlatformVoucher, goods-s.ShopDiscount), Commission: s.Commission,
		}
		if sum != want {
			t.Fatalf("all undos of %+v give %+v, want %+v", s, sum, want)
		}
	})
}

func TestGoodsAndTheirVoucherAddUpToTheGoodsSold(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := anySale(t)
		calc, err := undocalc.New(s)
		if err != nil {
			t.Fatalf("%+v: %v", s, err)
		}
		var lines int64
		for _, l := range s.Lines {
			lines += l.Net
		}
		var done undocalc.Done
		var sum int64
		for step, steps := 0, rapid.IntRange(0, 10).Draw(t, "steps"); step <= steps; step++ {
			ask := undocalc.Ask{Cancel: step == steps}
			if !ask.Cancel {
				if rapid.Bool().Draw(t, "goodwill") {
					ask.FreeGoods = rapid.Int64Range(0, calc.GoodsPaid()).Draw(t, "free goods")
				} else {
					ask.Units = make([]int64, len(s.Lines))
					for i, l := range s.Lines {
						left := l.Quantity
						if done.Units != nil {
							left -= done.Units[i]
						}
						ask.Units[i] = rapid.Int64Range(0, left).Draw(t, "units")
					}
				}
			}
			got, next, err := calc.Decide(done, ask)
			if err != nil {
				t.Fatalf("%+v after %+v: %v", ask, done, err)
			}
			if got.Goods < 0 || got.GoodsVoucher < 0 || got.GoodsVoucher > got.Voucher {
				t.Fatalf("%+v gives %+v", ask, got)
			}
			done = next
			sum += got.Goods + got.GoodsVoucher
		}
		if want := lines - s.ShopDiscount; sum != want {
			t.Fatalf("the goods and their voucher of %+v give %d, want %d", s, sum, want)
		}
	})
}

func TestAnImpossibleSaleIsRefused(t *testing.T) {
	one := []undocalc.Line{{Quantity: 1, Net: 100}}
	for name, s := range map[string]undocalc.Sale{
		"no lines":                    {},
		"a quantity of 0":             {Lines: []undocalc.Line{{Quantity: 0, Net: 100}}},
		"a negative net":              {Lines: []undocalc.Line{{Quantity: 1, Net: -1}}},
		"a negative shop discount":    {Lines: one, ShopDiscount: -1},
		"a negative shipping fee":     {Lines: one, ShippingFee: -1},
		"a negative voucher":          {Lines: one, PlatformVoucher: -1},
		"negative xu":                 {Lines: one, Xu: -1},
		"a negative commission":       {Lines: one, Commission: -1},
		"a shop discount above goods": {Lines: one, ShopDiscount: 101, ShippingFee: 50},
		"discounts above its value":   {Lines: one, ShopDiscount: 60, PlatformVoucher: 41},
		"a money part below 0":        {Lines: one, PlatformVoucher: 60, Xu: 41},
		"goods above int64":           {Lines: []undocalc.Line{{Quantity: 1, Net: math.MaxInt64}, {Quantity: 1, Net: 1}}},
		"goods and fee above int64":   {Lines: []undocalc.Line{{Quantity: 1, Net: math.MaxInt64}}, ShippingFee: 1},
	} {
		calc, err := undocalc.New(s)
		if err == nil || !reflect.DeepEqual(calc, undocalc.Calc{}) {
			t.Errorf("%s: %+v, %v, want an error and no calculation", name, calc, err)
		}
	}
}

func twoUnits(t *testing.T) undocalc.Calc {
	t.Helper()
	calc, err := undocalc.New(undocalc.Sale{Lines: []undocalc.Line{{Quantity: 2, Net: 100}}, ShippingFee: 30})
	if err != nil {
		t.Fatal(err)
	}
	return calc
}

func TestMoreUnitsThanLeftAreRefused(t *testing.T) {
	calc := twoUnits(t)
	for _, tc := range []struct {
		done undocalc.Done
		ask  undocalc.Ask
	}{
		{ask: undocalc.Ask{Units: []int64{3}}},
		{done: undocalc.Done{Units: []int64{1}, Goods: 50}, ask: undocalc.Ask{Units: []int64{2}}},
	} {
		got, next, err := calc.Decide(tc.done, tc.ask)
		if err == nil || got != (undocalc.Parts{}) || !reflect.DeepEqual(next, undocalc.Done{}) {
			t.Errorf("%+v after %+v gives %+v, %+v, %v, want an error", tc.ask, tc.done, got, next, err)
		}
	}
}

func TestAnImpossibleAskIsRefused(t *testing.T) {
	calc := twoUnits(t)
	for name, tc := range map[string]struct {
		done undocalc.Done
		ask  undocalc.Ask
	}{
		"units of another order": {ask: undocalc.Ask{Units: []int64{1, 1}}},
		"negative units":         {ask: undocalc.Ask{Units: []int64{-1}}},
		"negative free goods":    {ask: undocalc.Ask{FreeGoods: -1}},
		"negative shipping":      {ask: undocalc.Ask{Shipping: -1}},
		"negative reserved":      {ask: undocalc.Ask{ReservedGoods: -1}},
		"negative held shipping": {ask: undocalc.Ask{ReservedShipping: -1}},
		"done of another order":  {done: undocalc.Done{Units: []int64{0, 0}}},
		"done units above":       {done: undocalc.Done{Units: []int64{3}}},
		"done goods above":       {done: undocalc.Done{Goods: 101}},
		"done shipping below 0":  {done: undocalc.Done{Shipping: -1}},
	} {
		if _, _, err := calc.Decide(tc.done, tc.ask); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
}

func TestDecideChangesNothingItWasGiven(t *testing.T) {
	calc := twoUnits(t)
	done, ask := undocalc.Done{Units: []int64{1}, Goods: 50}, undocalc.Ask{Units: []int64{1}}
	_, next, err := calc.Decide(done, ask)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(done.Units, []int64{1}) || !slices.Equal(ask.Units, []int64{1}) || !slices.Equal(next.Units, []int64{2}) {
		t.Errorf("done %v, ask %v, next %v", done.Units, ask.Units, next.Units)
	}
}

func TestAShareStaysInsideItsPart(t *testing.T) {
	for _, tc := range []struct{ part, done, whole, want int64 }{
		{100, 50, 200, 25},
		{100, 0, 200, 0},
		{100, -1, 200, 0},
		{0, 50, 200, 0},
		{100, 300, 200, 100},
		{100, 0, 0, 0},
		{math.MaxInt64, math.MaxInt64 - 1, math.MaxInt64, math.MaxInt64 - 1},
	} {
		if got := undocalc.Share(tc.part, tc.done, tc.whole); got != tc.want {
			t.Errorf("Share(%d, %d, %d) = %d, want %d", tc.part, tc.done, tc.whole, got, tc.want)
		}
	}
}

func split(money, xu, before, amount int64) (moneyPart, xuPart int64) {
	value := money + xu
	xuPart = undocalc.Share(xu, before+amount, value) - undocalc.Share(xu, before, value)
	return amount - xuPart, xuPart
}

func TestAnySplitClosesBothParts(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		money, xu := rapid.Int64Range(0, 1<<50).Draw(t, "money"), rapid.Int64Range(0, 1<<50).Draw(t, "xu")
		var before, sumMoney, sumXu int64
		for before < money+xu {
			amount := rapid.Int64Range(1, money+xu-before).Draw(t, "amount")
			m, x := split(money, xu, before, amount)
			if m < 0 || x < 0 || m+x != amount {
				t.Fatalf("a refund of %d after %d gives %d dong and %d xu", amount, before, m, x)
			}
			before += amount
			sumMoney += m
			sumXu += x
			if sumMoney > money || sumXu > xu {
				t.Fatalf("%d dong and %d xu of %d and %d are refunded", sumMoney, sumXu, money, xu)
			}
		}
		if sumMoney != money || sumXu != xu {
			t.Fatalf("all refunds give %d dong and %d xu, want %d and %d", sumMoney, sumXu, money, xu)
		}
	})
}

func TestASplitRoundsTheXuDown(t *testing.T) {
	for _, tc := range []struct{ money, xu, before, amount, wantMoney, wantXu int64 }{
		{60000, 40000, 0, 50000, 30000, 20000},
		{60000, 40000, 50000, 50000, 30000, 20000},
		{2, 1, 0, 1, 1, 0},
		{2, 1, 1, 1, 1, 0},
		{2, 1, 2, 1, 0, 1},
		{500, 0, 0, 200, 200, 0},
		{0, 500, 100, 200, 0, 200},
	} {
		if m, x := split(tc.money, tc.xu, tc.before, tc.amount); m != tc.wantMoney || x != tc.wantXu {
			t.Errorf("%+v gives %d dong and %d xu", tc, m, x)
		}
	}
}
