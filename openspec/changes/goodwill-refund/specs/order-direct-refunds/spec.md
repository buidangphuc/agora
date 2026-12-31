## RENAMED Requirements

- FROM: `### Requirement: The seller sees a direct refund before shipping`
- TO: `### Requirement: The seller sees a goodwill refund before shipping`

## MODIFIED Requirements

### Requirement: The seller sees a goodwill refund before shipping

`Order.direct_refunded_amount` SHALL carry the sum of the values of the goodwill refunds of the order. The order detail of the seller app SHALL show a line "Đã hoàn thiện chí" below the total when it is above 0, and a warning with the amount only
when the order also has a paid time: a cash order without one is completed and its seller still owes the cash, which the returns tab says. The page of an order in the admin app SHALL show the same sum.

#### Scenario: Direct refund: The seller reads the refunded amount on the order
- **WHEN** a seller opens a paid order with goodwill refunds of 150000 and 50000
- **THEN** a warning and the price summary name 200000
- **AND** an order with a decided return and without a goodwill refund shows neither
- **AND** a completed cash order with a goodwill refund shows the line and no warning
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderDetailView.test.tsx` `shows no shipping warning on a cash order whose seller still owes the refund`, `apps/seller/src/features/seller/OrderDetailView.test.tsx` `shows a goodwill refund above the order and in the summary`, `apps/seller/src/features/seller/OrderDetailView.test.tsx` `shows no refund when nothing was given back`, `contexts/ordering/order/internal/store/goodwill_test.go` `TestAnOrderCarriesTheSumOfItsGoodwillRefunds`

#### Scenario: Direct refund: The refund reaches the seller, the buyer and the figures
- **GIVEN** a paid order of 2 units of 300000
- **WHEN** the seller refunds 300000 through the API
- **THEN** the seller's revenue reads 300000 with 2 units and 1 order, the order carries the refund, and the buyer has one "Đơn hàng được chấp nhận hoàn tiền" notification
- **AND** a return above what is left is refused
- **VERIFIED BY**: `e2e/tests/e2e/features/order/direct_refund.feature` `Direct refund: The refund reaches the seller, the buyer and the figures`

## REMOVED Requirements

### Requirement: A direct refund is recorded on the order once

**Reason**: `order` decides these refunds itself and writes an undo, so there is nothing to record afterwards.

**Migration**: `goodwill-refunds`, "Order decides a goodwill refund like every other undo". Development data is reset.

### Requirement: The recorded refund names the sale it corrects

**Reason**: `OrderRefundRecorded` is no longer written. `UndoDecided` carries the lines, the paid time, the goods paid and the sums.

**Migration**: Readers take `UndoDecided` (`undo-readers`).
