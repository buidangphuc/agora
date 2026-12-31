// Package undocalc computes every part of an undo of a sale.
package undocalc

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"slices"
)

// Share is the portion of part that belongs to done out of whole, rounded down. It is the whole part
// when done reaches whole, and 0 when whole is 0 or less.
func Share(part, done, whole int64) int64 {
	switch {
	case part <= 0 || done <= 0 || whole <= 0:
		return 0
	case done >= whole:
		return part
	}
	n := new(big.Int).Mul(big.NewInt(part), big.NewInt(done))
	return n.Div(n, big.NewInt(whole)).Int64()
}

// Line is one line of a sale. Net is the unit price times the quantity less the bundle discount.
type Line struct {
	Quantity, Net int64
}

// Sale is what was sold and how it was paid.
type Sale struct {
	Lines                                                      []Line
	ShopDiscount, ShippingFee, PlatformVoucher, Xu, Commission int64
}

// Parts is what one undo gives back.
type Parts struct {
	Goods, Shipping, Money, Xu, Voucher, GoodsVoucher, Commission int64
}

// Done is what the earlier undos of a sale have undone. The zero value is a sale without an undo.
type Done struct {
	Units                       []int64
	Goods, Shipping             int64
	GoodsClosed, ShippingClosed bool
}

// Ask is one undo. The reserved amounts belong to other open claims.
type Ask struct {
	Cancel           bool
	Units            []int64
	FreeGoods        int64
	Shipping         int64
	ShippingDue      bool
	ReservedGoods    int64
	ReservedShipping int64
}

// Calc computes the undos of one sale.
type Calc struct {
	quantities, values        []int64
	goods, shipping           int64
	goodsVoucher, shipVoucher int64
	xu, commission            int64
}

// New refuses a sale that cannot exist.
func New(s Sale) (Calc, error) {
	if len(s.Lines) == 0 {
		return Calc{}, errors.New("undocalc: a sale without lines")
	}
	if min(s.ShopDiscount, s.ShippingFee, s.PlatformVoucher, s.Xu, s.Commission) < 0 {
		return Calc{}, errors.New("undocalc: a negative amount")
	}
	var lines int64
	for _, l := range s.Lines {
		if l.Quantity < 1 || l.Net < 0 {
			return Calc{}, fmt.Errorf("undocalc: a line of %d units worth %d", l.Quantity, l.Net)
		}
		if l.Net > math.MaxInt64-lines {
			return Calc{}, errors.New("undocalc: the goods are too large")
		}
		lines += l.Net
	}
	if s.ShopDiscount > lines {
		return Calc{}, errors.New("undocalc: the shop discount is above the goods")
	}
	goodsDue := lines - s.ShopDiscount
	if s.ShippingFee > math.MaxInt64-goodsDue {
		return Calc{}, errors.New("undocalc: the sale is too large")
	}
	value := goodsDue + s.ShippingFee - s.PlatformVoucher
	if value < 0 || s.Xu > value {
		return Calc{}, errors.New("undocalc: the discounts are above the value of the sale")
	}
	shipping := min(s.ShippingFee, value)
	goodsVoucher := min(s.PlatformVoucher, goodsDue)
	c := Calc{
		goods: value - shipping, shipping: shipping,
		goodsVoucher: goodsVoucher, shipVoucher: s.PlatformVoucher - goodsVoucher,
		xu: s.Xu, commission: s.Commission,
	}
	var before int64
	for _, l := range s.Lines {
		c.quantities = append(c.quantities, l.Quantity)
		c.values = append(c.values, Share(c.goods, before+l.Net, lines)-Share(c.goods, before, lines))
		before += l.Net
	}
	return c, nil
}

// LineValue is the part of the value of the sale that line i carries.
func (c Calc) LineValue(i int) int64 { return c.values[i] }

// GoodsPaid is the part of the value of the sale that paid goods.
func (c Calc) GoodsPaid() int64 { return c.goods }

// ShippingPaid is the part of the value of the sale that paid shipping.
func (c Calc) ShippingPaid() int64 { return c.shipping }

// Undone gives the parts that belong to what is undone.
func (c Calc) Undone(d Done) Parts {
	value := d.Goods + d.Shipping
	xu := Share(c.xu, value, c.goods+c.shipping)
	goodsVoucher := back(c.goodsVoucher, 0, d.Goods, c.goods, d.GoodsClosed)
	return Parts{
		Goods: d.Goods, Shipping: d.Shipping, Money: value - xu, Xu: xu,
		GoodsVoucher: goodsVoucher,
		Voucher:      goodsVoucher + back(c.shipVoucher, 0, d.Shipping, c.shipping, d.ShippingClosed),
		Commission:   back(c.commission, 0, d.Goods, c.goods, d.GoodsClosed),
	}
}

// Decide gives the parts of an undo and what is undone after it. It caps goods and shipping by what
// is left.
func (c Calc) Decide(done Done, ask Ask) (Parts, Done, error) {
	before, err := c.check(done, ask)
	if err != nil {
		return Parts{}, Done{}, err
	}
	after := slices.Clone(before)
	var asked int64
	all := true
	for i, quantity := range c.quantities {
		var n int64
		if ask.Units != nil {
			n = ask.Units[i]
		}
		if ask.Cancel {
			n = quantity - before[i]
		}
		if n < 0 || n > quantity-before[i] {
			return Parts{}, Done{}, fmt.Errorf("undocalc: %d units of line %d, %d are left", n, i, quantity-before[i])
		}
		after[i] += n
		asked += Share(c.values[i], after[i], quantity) - Share(c.values[i], before[i], quantity)
		all = all && after[i] == quantity
	}

	goods, shipping := c.goods-done.Goods, c.shipping-done.Shipping
	closesShipping := ask.Cancel || (ask.ShippingDue && all)
	if !ask.Cancel {
		left := max(0, goods-ask.ReservedGoods)
		if asked >= left || ask.FreeGoods >= left-asked {
			goods = left
		} else {
			goods = asked + ask.FreeGoods
		}
		due := ask.Shipping
		if closesShipping {
			due = c.shipping
		}
		shipping = min(due, max(0, shipping-ask.ReservedShipping))
	}

	next := Done{
		Units: after, Goods: done.Goods + goods, Shipping: done.Shipping + shipping,
		GoodsClosed:    done.GoodsClosed || ask.Cancel || all,
		ShippingClosed: done.ShippingClosed || closesShipping,
	}
	p := Parts{Goods: goods, Shipping: shipping}
	value, valueBefore, valueWhole := goods+shipping, done.Goods+done.Shipping, c.goods+c.shipping
	p.Xu = Share(c.xu, valueBefore+value, valueWhole) - Share(c.xu, valueBefore, valueWhole)
	p.Money = value - p.Xu
	closedGoods, closedShipping := next.GoodsClosed && !done.GoodsClosed, next.ShippingClosed && !done.ShippingClosed
	p.GoodsVoucher = back(c.goodsVoucher, done.Goods, next.Goods, c.goods, closedGoods)
	p.Voucher = p.GoodsVoucher + back(c.shipVoucher, done.Shipping, next.Shipping, c.shipping, closedShipping)
	p.Commission = back(c.commission, done.Goods, next.Goods, c.goods, closedGoods)
	return p, next, nil
}

func back(part, before, after, whole int64, closes bool) int64 {
	if whole > 0 {
		return Share(part, after, whole) - Share(part, before, whole)
	}
	if closes {
		return part
	}
	return 0
}

func (c Calc) check(done Done, ask Ask) ([]int64, error) {
	if min(ask.FreeGoods, ask.Shipping, ask.ReservedGoods, ask.ReservedShipping) < 0 {
		return nil, errors.New("undocalc: a negative ask")
	}
	if ask.Units != nil && len(ask.Units) != len(c.quantities) {
		return nil, fmt.Errorf("undocalc: units of %d lines, the sale has %d", len(ask.Units), len(c.quantities))
	}
	if done.Goods < 0 || done.Goods > c.goods || done.Shipping < 0 || done.Shipping > c.shipping {
		return nil, fmt.Errorf("undocalc: %d goods and %d shipping cannot be undone", done.Goods, done.Shipping)
	}
	before := make([]int64, len(c.quantities))
	if done.Units == nil {
		return before, nil
	}
	if len(done.Units) != len(c.quantities) {
		return nil, fmt.Errorf("undocalc: undone units of %d lines, the sale has %d", len(done.Units), len(c.quantities))
	}
	for i, n := range done.Units {
		if n < 0 || n > c.quantities[i] {
			return nil, fmt.Errorf("undocalc: %d undone units of line %d", n, i)
		}
		before[i] = n
	}
	return before, nil
}
