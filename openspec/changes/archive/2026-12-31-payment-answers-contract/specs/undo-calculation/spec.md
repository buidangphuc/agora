## MODIFIED Requirements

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
