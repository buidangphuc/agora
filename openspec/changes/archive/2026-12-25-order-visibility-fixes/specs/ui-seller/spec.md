## ADDED Requirements

### Requirement: The seller order detail shows bundle lines

The items table of the seller order detail, and of the packing slip, SHALL show the tag "Combo" on every line with a `bundle_id`, and "Giảm giá combo" with the `bundle_discount` of the line when it is above zero. The line total SHALL be unit price times quantity minus `bundle_discount`, so the line totals add up to the goods amount of the order. A line without a bundle SHALL show neither.

#### Scenario: Order visibility: A mixed order shows which lines belong to a bundle
- **WHEN** a seller opens an order with two bundle lines and one plain line, on the order page and on the print page
- **THEN** both bundle lines show "Combo" and their own discount, the plain line shows neither, and the line totals add up to "Tiền hàng"
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderDetailView.test.tsx` `tags the bundle lines of a mixed order and the line totals add up to the goods amount`, `apps/seller/src/app/seller/orders/print/page.test.tsx` `prints the bundle tag and discount on the slip`

#### Scenario: Order visibility: The order view carries the bundle of a line
- **WHEN** an order with a bundle line and a plain line is mapped to the shared order view
- **THEN** the bundle line has its `bundle_id` and `bundle_discount`, and the plain line has an empty id and a discount of 0
- **VERIFIED BY**: `packages/web/contract/src/views/orders.test.ts` `Order visibility: ViewOrderItem carries the bundle id and discount`
