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
	Stored *struct {
		Quantities []int64 `json:"quantities"`
		Values     []int64 `json:"values"`
	} `json:"stored"`
	Steps []struct {
		Ask struct {
			Cancel           bool    `json:"cancel"`
			Units            []int64 `json:"units"`
			FreeGoods        int64   `json:"free_goods"`
			Shipping         int64   `json:"shipping"`
			ShippingDue      bool    `json:"shipping_due"`
			ReservedGoods    int64   `json:"reserved_goods"`
			ReservedShipping int64   `json:"reserved_shipping"`
			GoodsAtMost      *int64  `json:"goods_at_most"`
			NotCounted       []int64 `json:"not_counted"`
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
		LineGoods   []int64 `json:"line_goods"`
		GoodsClosed *bool   `json:"goods_closed"`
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
			if v.Stored != nil {
				if calc, err = calc.WithLines(v.Stored.Quantities, v.Stored.Values); err != nil {
					t.Fatal(err)
				}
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
				if step.LineGoods != nil {
					if parts := calc.LineParts(done, step.Ask.Units, got.Goods); !slices.Equal(parts, step.LineGoods) {
						t.Fatalf("step %d gives %v on its lines, want %v", i+1, parts, step.LineGoods)
					}
				}
				if step.GoodsClosed != nil && next.GoodsClosed != *step.GoodsClosed {
					t.Fatalf("step %d leaves goods closed %v", i+1, next.GoodsClosed)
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

func worked(t *testing.T) undocalc.Calc {
	t.Helper()
	calc, err := undocalc.New(undocalc.Sale{
		Lines:        []undocalc.Line{{Quantity: 3, Net: 297000}, {Quantity: 1, Net: 180000}},
		ShopDiscount: 30000, ShippingFee: 32000, PlatformVoucher: 50000, Xu: 37000, Commission: 22350,
	})
	if err != nil {
		t.Fatal(err)
	}
	return calc
}

func decide(t *testing.T, calc undocalc.Calc, done undocalc.Done, ask undocalc.Ask) (undocalc.Parts, undocalc.Done) {
	t.Helper()
	parts, next, err := calc.Decide(done, ask)
	if err != nil {
		t.Fatalf("%+v after %+v: %v", ask, done, err)
	}
	return parts, next
}

func TestTheExampleOfThePlanByLines(t *testing.T) {
	sale := worked(t)
	values := []int64{sale.LineValue(0), sale.LineValue(1)}
	spread, err := undocalc.Spread(sale.GoodsPaid(), []int64{297000, 180000})
	if err != nil {
		t.Fatal(err)
	}
	if want := []int64{247188, 149812}; !slices.Equal(values, want) || !slices.Equal(spread, want) {
		t.Fatalf("lines are worth %v and %v, want %v", values, spread, want)
	}
	whole, err := undocalc.New(undocalc.Sale{
		Lines: []undocalc.Line{{Quantity: 1, Net: 447000}}, ShippingFee: 32000, PlatformVoucher: 50000, Xu: 37000, Commission: 22350,
	})
	if err != nil {
		t.Fatal(err)
	}
	calc, err := whole.WithLines([]int64{3, 1}, values)
	if err != nil {
		t.Fatal(err)
	}
	var done undocalc.Done
	for i, step := range []struct {
		ask             undocalc.Ask
		goods, shipping int64
		lines           []int64
	}{
		{ask: undocalc.Ask{Units: []int64{1, 0}}, goods: 82396, lines: []int64{82396, 0}},
		{ask: undocalc.Ask{FreeGoods: 20000}, goods: 20000, lines: []int64{0, 0}},
		{ask: undocalc.Ask{Units: []int64{2, 1}, ShippingDue: true}, goods: 294604, shipping: 32000, lines: []int64{154315, 140289}},
	} {
		parts, next := decide(t, calc, done, step.ask)
		lines := calc.LineParts(done, step.ask.Units, parts.Goods)
		if parts.Goods != step.goods || parts.Shipping != step.shipping || !slices.Equal(lines, step.lines) {
			t.Fatalf("step %d gives %+v on %v", i+1, parts, lines)
		}
		done = next
	}
}

func TestStoredValuesThatDoNotFitAreRefused(t *testing.T) {
	calc := worked(t)
	for name, lines := range map[string]struct{ quantities, values []int64 }{
		"1 less":           {[]int64{3, 1}, []int64{247187, 149812}},
		"1 more":           {[]int64{3, 1}, []int64{247189, 149812}},
		"a line missing":   {[]int64{3}, []int64{247188}},
		"a value missing":  {[]int64{3, 1}, []int64{397000}},
		"no lines":         {nil, nil},
		"a quantity of 0":  {[]int64{3, 0}, []int64{247188, 149812}},
		"a negative value": {[]int64{3, 1}, []int64{397001, -1}},
		"above int64":      {[]int64{3, 1}, []int64{math.MaxInt64, math.MaxInt64}},
	} {
		got, err := calc.WithLines(lines.quantities, lines.values)
		if err == nil || !reflect.DeepEqual(got, undocalc.Calc{}) {
			t.Errorf("%s: %+v, %v, want an error and no calculation", name, got, err)
		}
	}
	for name, bad := range map[string]struct {
		goods int64
		nets  []int64
	}{
		"goods without a net": {100, []int64{0, 0}},
		"goods without lines": {100, nil},
		"negative goods":      {-1, []int64{1}},
		"a negative net":      {100, []int64{101, -1}},
		"nets above int64":    {100, []int64{math.MaxInt64, 1}},
	} {
		if got, err := undocalc.Spread(bad.goods, bad.nets); err == nil || got != nil {
			t.Errorf("%s: %v, %v, want an error and no values", name, got, err)
		}
	}
	if got, err := undocalc.Spread(0, []int64{0, 0}); err != nil || !slices.Equal(got, []int64{0, 0}) {
		t.Errorf("no goods over free lines: %v, %v", got, err)
	}
}

func oneUnit(t *testing.T) undocalc.Calc {
	t.Helper()
	calc, err := undocalc.New(undocalc.Sale{Lines: []undocalc.Line{{Quantity: 1, Net: 100000}}, ShippingFee: 30000})
	if err != nil {
		t.Fatal(err)
	}
	return calc
}

func TestUnitsThatDoNotCountGiveNoFee(t *testing.T) {
	calc := oneUnit(t)
	for _, atMost := range []int64{60000, 100000} {
		parts, next := decide(t, calc, undocalc.Done{}, undocalc.Ask{
			Units: []int64{1}, NotCounted: []int64{1}, GoodsAtMost: &atMost, ShippingDue: true,
		})
		if parts.Goods != atMost || parts.Shipping != 0 || next.GoodsClosed != (atMost == 100000) || next.ShippingClosed {
			t.Fatalf("at most %d gives %+v, %+v", atMost, parts, next)
		}
		if !slices.Equal(next.NotCounted, []int64{1}) {
			t.Fatalf("not counted %v", next.NotCounted)
		}
		if _, _, err := calc.Decide(next, undocalc.Ask{Units: []int64{1}}); err == nil {
			t.Fatal("the unit is undone again")
		}
		rest, after := decide(t, calc, next, undocalc.Ask{FreeGoods: math.MaxInt64, ShippingDue: true})
		if rest.Goods != 100000-atMost || rest.Shipping != 0 || !after.GoodsClosed {
			t.Fatalf("the rest after %d gives %+v, %+v", atMost, rest, after)
		}
	}
	for name, ask := range map[string]undocalc.Ask{
		"more than its units": {Units: []int64{0}, NotCounted: []int64{1}},
		"negative":            {Units: []int64{1}, NotCounted: []int64{-1}},
		"of another order":    {Units: []int64{1}, NotCounted: []int64{0, 0}},
		"a negative limit":    {GoodsAtMost: new(int64(-1))},
	} {
		if _, _, err := calc.Decide(undocalc.Done{}, ask); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}
	for name, done := range map[string]undocalc.Done{
		"more than undone": {Units: []int64{0}, NotCounted: []int64{1}},
		"negative":         {Units: []int64{1}, NotCounted: []int64{-1}},
		"of another order": {NotCounted: []int64{0, 0}},
	} {
		if _, _, err := calc.Decide(done, undocalc.Ask{}); err == nil {
			t.Errorf("done %s is accepted", name)
		}
	}
}

func TestShippingFollowsTheUnits(t *testing.T) {
	calc, err := undocalc.New(undocalc.Sale{Lines: []undocalc.Line{{Quantity: 2, Net: 200000}}, ShippingFee: 30000})
	if err != nil {
		t.Fatal(err)
	}
	unit := undocalc.Ask{Units: []int64{1}, ShippingDue: true}
	_, byAmount := decide(t, calc, undocalc.Done{}, undocalc.Ask{FreeGoods: 100000})
	first, done := decide(t, calc, byAmount, unit)
	if first.Goods != 100000 || first.Shipping != 0 || !done.GoodsClosed {
		t.Fatalf("the first unit gives %+v, %+v", first, done)
	}
	second, _ := decide(t, calc, done, unit)
	if second.Goods != 0 || second.Shipping != 30000 {
		t.Fatalf("the second unit gives %+v", second)
	}
	_, byUnit := decide(t, calc, undocalc.Done{}, unit)
	rest, done := decide(t, calc, byUnit, undocalc.Ask{FreeGoods: 100000, ShippingDue: true})
	if rest.Goods != 100000 || rest.Shipping != 0 || !done.GoodsClosed {
		t.Fatalf("the rest by amount gives %+v, %+v", rest, done)
	}
}

func TestAnAwardGivesTheShippingItNames(t *testing.T) {
	calc := worked(t)
	atMost := int64(397000)
	parts, next := decide(t, calc, undocalc.Done{}, undocalc.Ask{
		Units: []int64{3, 1}, NotCounted: []int64{3, 1}, GoodsAtMost: &atMost, Shipping: 3000,
	})
	want := undocalc.Parts{
		Goods: 397000, Shipping: 3000, Money: 365502, Xu: 34498, Voucher: 50000, GoodsVoucher: 50000, Commission: 22350,
	}
	if parts != want || !next.GoodsClosed || next.ShippingClosed {
		t.Fatalf("the award gives %+v, %+v", parts, next)
	}
}

func TestAnySeriesByStoredLinesClosesTheOrder(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		s := anySale(t)
		sale, err := undocalc.New(s)
		if err != nil {
			t.Fatalf("%+v: %v", s, err)
		}
		n := rapid.IntRange(1, 4).Draw(t, "stored lines")
		quantities, weights := make([]int64, n), make([]int64, n)
		for i := range n {
			quantities[i] = rapid.Int64Range(1, 4).Draw(t, "stored quantity")
			weights[i] = rapid.Int64Range(1, 1<<40).Draw(t, "weight")
		}
		values, err := undocalc.Spread(sale.GoodsPaid(), weights)
		if err != nil {
			t.Fatal(err)
		}
		calc, err := sale.WithLines(quantities, values)
		if err != nil {
			t.Fatalf("%v of %d: %v", values, sale.GoodsPaid(), err)
		}
		var done undocalc.Done
		var sum undocalc.Parts
		for step, cancelled := 0, false; !cancelled; step++ {
			cancelled = step > 8 || rapid.IntRange(0, 5).Draw(t, "cancel") == 0
			ask := undocalc.Ask{Cancel: cancelled}
			goodwill := !cancelled && rapid.IntRange(0, 3).Draw(t, "goodwill") == 0
			switch {
			case goodwill:
				ask.FreeGoods = rapid.Int64Range(0, calc.GoodsPaid()).Draw(t, "free goods")
			case !cancelled:
				ask.Units, ask.NotCounted = make([]int64, n), make([]int64, n)
				for i := range n {
					left := quantities[i]
					if done.Units != nil {
						left -= done.Units[i]
					}
					ask.Units[i] = rapid.Int64Range(0, left).Draw(t, "units")
					if rapid.IntRange(0, 3).Draw(t, "not counted") == 0 {
						ask.NotCounted[i] = rapid.Int64Range(0, ask.Units[i]).Draw(t, "of them")
					}
				}
				ask.ShippingDue = rapid.Bool().Draw(t, "shipping due")
				if rapid.Bool().Draw(t, "cut") {
					ask.GoodsAtMost = new(rapid.Int64Range(0, calc.GoodsPaid()).Draw(t, "at most"))
				}
			}
			if !cancelled && rapid.IntRange(0, 3).Draw(t, "names shipping") == 0 {
				ask.Shipping = rapid.Int64Range(0, calc.ShippingPaid()).Draw(t, "shipping")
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
			if ask.GoodsAtMost != nil && got.Goods > *ask.GoodsAtMost {
				t.Fatalf("%+v passes its limit: %+v", ask, got)
			}
			all := true
			for i := range n {
				all = all && next.Units != nil && next.Units[i] == quantities[i] && (next.NotCounted == nil || next.NotCounted[i] == 0)
			}
			if !cancelled && ask.Shipping == 0 && got.Shipping > 0 && !all {
				t.Fatalf("%+v gives shipping before every unit counts: %+v", ask, next)
			}
			if calc.GoodsPaid() > 0 && next.Goods == calc.GoodsPaid() && !next.GoodsClosed || (all && !next.GoodsClosed) {
				t.Fatalf("%+v leaves the goods open: %+v", ask, next)
			}
			if ask.Units != nil {
				var lines int64
				for _, part := range calc.LineParts(done, ask.Units, got.Goods) {
					if part < 0 {
						t.Fatalf("%+v gives a negative line", ask)
					}
					lines += part
				}
				if lines != got.Goods {
					t.Fatalf("the lines of %+v give %d, the undo %d", ask, lines, got.Goods)
				}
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
		if sum.Goods != calc.GoodsPaid() || sum.Shipping != calc.ShippingPaid() || sum.Xu != s.Xu || sum.Voucher != s.PlatformVoucher || sum.Commission != s.Commission {
			t.Fatalf("all undos of %+v give %+v", s, sum)
		}
	})
}
