# undo-calculation Specification

## Purpose
One function computes what an undo of a sale gives back: goods, shipping, money, xu, platform voucher and commission. The design is in `docs/adr/0029-order-decides-every-undo.md`.

## Requirements

### Requirement: One function computes every part of an undo

The package `undocalc` SHALL compute the goods, shipping, money, xu, platform voucher and commission of an undo from the parts of the sale and what was undone before. Every amount
SHALL be the difference of two cumulative shares `floor(part x done / whole)`, and the whole part when `done` reaches `whole`. The computation SHALL use integer arithmetic only.

#### Scenario: A series of undos closes every part

- **WHEN** an order of 3 x 99000 and one item of 180000 with a shop discount of 30000, shipping 32000, a platform voucher of 50000, 37000 xu and a commission of 22350 is undone by one unit, by 20000 of goodwill and by the rest with shipping
- **THEN** the money is 75290, 18275 and 298435, the xu 7106, 1725 and 28169, the voucher 10377, 2519 and 37104, the commission 4638, 1126 and 16586, and the sums are 392000, 37000, 50000 and 22350
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestVectors`

#### Scenario: Any order undone in any steps ends at exactly its parts

- **WHEN** a random order is undone unit by unit with goodwill refunds between, and by a cancel at a random point
- **THEN** no part is negative and the sums equal the money, xu, voucher and commission of the order
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestAnySeriesOfUndosClosesTheOrder`

#### Scenario: An impossible sale is refused

- **WHEN** a sale has no lines, a negative amount, a quantity of 0 or discounts above its value
- **THEN** `New` returns an error and no parts
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestAnImpossibleSaleIsRefused`

### Requirement: Voucher and commission follow goods

The commission and the part of the platform voucher that paid goods SHALL go back in proportion to the goods undone; the part of the voucher that paid shipping SHALL go back in proportion to the shipping undone. `undocalc` SHALL name the first part on its own. The goods of an undo and this part SHALL add up, over all undos that close an order, to exactly the goods sold after the shop discount.

#### Scenario: A return of all goods without shipping leaves the seller the shipping fee

- **WHEN** every unit of the order above is returned and shipping is not due
- **THEN** the goods are 397000, the shipping 0, the voucher 50000 and the commission 22350
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestVectors`

#### Scenario: Goods and their voucher add up to the goods sold

- **WHEN** a random order, also one whose vouchers paid all goods or everything, is undone in random steps and then cancelled
- **THEN** the goods and the goods part of the voucher sum to the lines less the shop discount, and no step has a negative part
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestGoodsAndTheirVoucherAddUpToTheGoodsSold`

### Requirement: An order that vouchers paid is closed by its units

When a part of the order has no value to measure by, `undocalc` SHALL give back the whole voucher and commission of that part with the undo that closes it, and nothing before.

#### Scenario: A cancel of an order that vouchers paid in full

- **WHEN** an order of 100000 with shipping 30000 and a platform voucher of 130000 is cancelled
- **THEN** the value is 0, the voucher 130000 and the commission 5000
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestVectors`

#### Scenario: A change of mind keeps the shipping voucher with the seller

- **WHEN** every unit of the same order is returned and shipping is not due
- **THEN** the voucher is 100000 and the commission 5000
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestVectors`

### Requirement: An undo never passes what is left

`undocalc` SHALL cap the goods and the shipping of an undo, each by what is left after the earlier undos and the reservations of others, and SHALL refuse a sale or an ask that cannot exist.

#### Scenario: Shipping that was given back is not given twice

- **WHEN** the shipping of an order is undone by goodwill and all goods are then returned with shipping due
- **THEN** the return gives back no shipping
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestVectors`

#### Scenario: More units than are left are refused

- **WHEN** an undo asks for more units of a line than are left
- **THEN** `Decide` returns an error and no parts
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestMoreUnitsThanLeftAreRefused`
