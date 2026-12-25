## MODIFIED Requirements

### Requirement: Platform discount is prorated by group subtotal

The quote function SHALL split a platform voucher discount `D` computed once on the selection subtotal across the groups: each group's `platform_discount_amount` SHALL be `D * group.items_subtotal / selection_subtotal` by integer division without overflow, and the remainder `D - sum(shares)` SHALL go to the group with the largest `items_subtotal`, ties to the lowest `seller_id`. A share SHALL be neither negative nor, while `D` is at most the selection subtotal, above the `items_subtotal` of its group; a remainder that does not fit SHALL move to the next largest group in the same order. A share SHALL then be capped at `items_subtotal + shipping_fee - shop_discount_amount` of its group; the part above the cap is lost and SHALL NOT move to another group. A quote without an address has a `shipping_fee` of 0 and SHALL cap with it. A group `total_amount` SHALL be `items_subtotal + shipping_fee - shop_discount_amount - platform_discount_amount`, which is never negative. The shares SHALL sum to `D` unless a share was capped, and the response `total_amount` SHALL equal the sum of the group totals.

#### Scenario: Multishop checkout: Platform discount splits across groups and sums back
- **WHEN** a platform voucher discount of 10001 is split over groups of items_subtotal 200000, 100000 and 100000
- **THEN** the shares are 5001, 2500 and 2500 and sum to 10001
- **VERIFIED BY**: `order` `internal/order` `TestQuoteCheckoutProratesPlatformDiscount`

#### Scenario: Multishop checkout: Remainder ties go to the lowest seller id
- **WHEN** a platform discount of 100000 is split over three groups of equal items_subtotal 100000
- **THEN** the shares are 33334 for the lowest seller id and 33333 for each of the others
- **VERIFIED BY**: `order` `internal/order` `TestQuoteCheckoutRemainderTieLowestSellerID`

#### Scenario: Multishop checkout: A single group takes the whole platform discount
- **WHEN** a platform discount of 50000 applies to a selection with one group
- **THEN** that group's platform_discount_amount is 50000
- **VERIFIED BY**: `order` `internal/order` `TestQuoteCheckoutSingleGroupWholeDiscount`

#### Scenario: Multishop checkout: Stacked discounts never make a negative total
- **WHEN** a group of items_subtotal 100000 and shipping_fee 35000 carries a shop discount of 100000 and a platform share of 60000
- **THEN** that group's platform_discount_amount is 35000, its total_amount is 0 and the response total_amount equals the sum of the group totals
- **VERIFIED BY**: `order` `internal/order` `TestQuoteCheckoutClampsGroupTotalAtZero`

#### Scenario: Multishop checkout: Totals always add up
- **WHEN** the quote function runs over a table of selections with 1 to 5 groups, free and paid shipping, and shop and platform discounts
- **THEN** for every row the sum of group totals equals the response total_amount and the platform shares equal D unless a group total is 0
- **VERIFIED BY**: `order` `internal/order` `TestQuoteCheckoutTableTotalsInvariant`

#### Scenario: Discount shares: A platform share never exceeds the items of its group
- **WHEN** a platform discount of 1799999 is split over three groups of items_subtotal 600000
- **THEN** the shares are 600000, 600000 and 599999 by ascending seller id and the response total_amount is 1
- **VERIFIED BY**: `contexts/ordering/order/internal/order/discount_split_test.go` `TestPlatformDiscountRestMovesToTheNextShopWithRoom`, `contexts/ordering/order/internal/order/checkoutquote_property_test.go` `TestPlatformDiscountNearTheCartTotalStaysWithinEveryShop`

#### Scenario: Discount shares: A platform discount on a large cart follows the subtotals
- **WHEN** a platform discount of 5000000000 is split over groups of items_subtotal 4000000000 and 6000000000
- **THEN** the shares are 2000000000 and 3000000000
- **VERIFIED BY**: `contexts/ordering/order/internal/order/discount_split_test.go` `TestPlatformDiscountOfBillionDongShopsIsSplitBySubtotal`, `contexts/ordering/order/internal/order/checkoutquote_property_test.go` `TestPlatformDiscountFollowsTheSubtotalsForEveryCart`

#### Scenario: Voucher share cap: An oversized voucher pair keeps the breakdown of the order
- **WHEN** a shop voucher and a platform voucher each cover the whole subtotal of an order, the order is placed and its `OrderPaidEvent` is built
- **THEN** items_subtotal + shipping_fee - discount_amount equals total_amount 0, and the event carries items, fee, shop and platform discount
- **VERIFIED BY**: `contexts/ordering/order/internal/order/voucher_share_cap_test.go` `TestAnOversizedVoucherPairKeepsTheBreakdown`

#### Scenario: Voucher share cap: A preview without an address adds up
- **WHEN** a buyer without an address previews a shop group with a shop voucher and a platform voucher that together exceed its items
- **THEN** the group shows shipping_fee 0, total_amount 0 and a platform share of items_subtotal - shop discount
- **VERIFIED BY**: `contexts/ordering/order/internal/order/voucher_share_cap_test.go` `TestAPreviewWithoutAnAddressCapsTheShareWithoutAFee`
