## Interface

```go
package undocalc

func Share(part, done, whole int64) int64

type Line struct { Quantity, Net int64 }
type Sale struct {
	Lines                                              []Line
	ShopDiscount, ShippingFee, PlatformVoucher, Xu, Commission int64
}
type Parts struct { Goods, Shipping, Money, Xu, Voucher, Commission int64 }
type Done struct {
	Units                      []int64
	Goods, Shipping            int64
	GoodsClosed, ShippingClosed bool
}
type Ask struct {
	Cancel            bool
	Units             []int64
	FreeGoods         int64
	Shipping          int64
	ShippingDue       bool
	ReservedGoods     int64
	ReservedShipping  int64
}

func New(s Sale) (Calc, error)
func (c Calc) LineValue(i int) int64
func (c Calc) GoodsPaid() int64
func (c Calc) ShippingPaid() int64
func (c Calc) Decide(done Done, ask Ask) (Parts, Done, error)
```

`Net` is unit price x quantity - bundle discount. `New` refuses negative amounts, no lines, a quantity below 1 and a money part below 0. `Decide` changes nothing that it was given.

## Rules

Section 7 of the plan, in its order. Details that the plan leaves open:

- `Share` with `whole <= 0` returns 0. The part of an order without value is closed by `GoodsClosed` and `ShippingClosed`: `Decide` gives the whole part once, when the undo closes it.
- The goods part closes when every unit is undone, or by a cancel. The shipping part closes by a cancel, or by a return that takes the last unit when `ShippingDue` is set.
- When `whole > 0` the closing marks are set as well, but the amounts come from the shares only.
- A cancel takes every unit and all goods and shipping that are left, reservations included.
- Goods and shipping are capped by what is left after `done` and the reservations of others. The answer is the capped amount; the caller compares it with what was asked.

## Rounding in `payment` in this step

`RefundedPart(part, refunded, value)` stays the one entry for commission and voucher share, and becomes `part` when `value == 0`, else `undocalc.Share`. `ReversalTarget` and `ClawbackTarget` go.
A payment that was refunded in part under the old rule can have booked 1 VND more than the new target; then the next difference can be -1. The code books only positive differences today
(`bookReversal`, `bookClawback`), so nothing is booked and the refund after it closes the rest.

`Share` of `refundsplit` answers the whole part for a value of 0; `Share` of `undocalc` answers 0. Every caller that can meet a value of 0 keeps its present result with an explicit branch, proven by a test.
