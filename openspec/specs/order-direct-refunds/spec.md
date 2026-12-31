# order-direct-refunds Specification

## Purpose
Defines how `order` records a refund that a seller or an admin made directly on the payment, outside a return or a cancel.

## Requirements

### Requirement: A direct refund is recorded on the order once

`order` SHALL consume `PaymentRefunded` with source `SELLER_OR_ADMIN` and, under the order row lock and in one transaction, store the refund key, add the amount to
`orders.direct_refunded_amount`, count it as undone (`undo-record`) and write one `OrderRefundRecorded` to `order.events`. A refund key that is stored already SHALL change
nothing. Refunds with another source SHALL be acknowledged without a change, because the order service started them. A refund without an order id, a
refund key or a positive amount, and a refund of an unknown order, SHALL be parked.

#### Scenario: Direct refund: A redelivered refund is recorded once
- **WHEN** a refund of 200000 of a paid order is delivered twice, the second time under another event id
- **THEN** the order has a direct refund of 200000 and one `OrderRefundRecorded` exists
- **VERIFIED BY**: `contexts/ordering/order/internal/events/direct_refund_test.go` `TestARedeliveredDirectRefundIsRecordedOnce`

#### Scenario: Direct refund: Refunds of returns and cancels are ignored
- **WHEN** `PaymentRefunded` events with the sources `RETURN`, `ORDER_CANCEL` and unspecified arrive
- **THEN** each is acknowledged and the order is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/events/direct_refund_test.go` `TestRefundsThatTheOrderStartedAreIgnored`

#### Scenario: Direct refund: A refund that names no order or no money is parked
- **WHEN** a `PaymentRefunded` of a seller has no order id, no refund key, an amount of 0 or an unknown order
- **THEN** it is parked without a retry and nothing is written
- **VERIFIED BY**: `contexts/ordering/order/internal/events/direct_refund_test.go` `TestAnUnusableDirectRefundIsParked`

#### Scenario: Direct refund: The refund that payment produces is the one that order reads
- **WHEN** the golden `PaymentRefunded` of `payment` is delivered to `order`
- **THEN** the order has the direct refund of that event
- **VERIFIED BY**: `contexts/ordering/order/internal/events/direct_refund_test.go` `TestTheRefundThatPaymentProducesIsRecorded`, `contexts/payment/payment/internal/events/refunded_contract_test.go` `TestTheRefundedEventMatchesTheGoldenFileThatOrderReads`

### Requirement: The recorded refund names the sale it corrects

`OrderRefundRecorded` SHALL carry the refund key, the order, its buyer and seller, the refunded money, the lines, the paid time and the goods amount in the form of `ReturnRefunded`,
and `cumulative_refunded_amount`: the sum of the settled returns and the direct refunds of the order, this one included. `ReturnRefunded` SHALL carry the
same sum. For an order that is cancelled or was never paid, `no_sale` SHALL be true. The event id SHALL be stable per refund key.

#### Scenario: Direct refund: Direct refunds and returns carry one running sum
- **GIVEN** a paid order of 535000 with 35000 shipping
- **WHEN** 100000 is refunded directly, a return of 200000 is refunded, and 235000 is refunded directly
- **THEN** the events carry the sums 100000, 300000 and 535000 with goods 500000, the lines and the paid time of the order
- **VERIFIED BY**: `contexts/ordering/order/internal/events/direct_refund_test.go` `TestDirectRefundsAndReturnsCarryOneRunningSum`

#### Scenario: Direct refund: A refund after the cancel corrects no sale
- **WHEN** a direct refund arrives for an order that is cancelled
- **THEN** it is recorded, its event has `no_sale`, and the order does not leave its status
- **VERIFIED BY**: `contexts/ordering/order/internal/events/direct_refund_test.go` `TestADirectRefundAfterTheCancelCorrectsNoSale`

#### Scenario: Direct refund: Goods refunded directly leave the sold count
- **WHEN** the goods amount of a paid order is refunded, part by a return and the rest directly
- **THEN** the sold count of its listings falls once, with the refund that completes the goods amount
- **VERIFIED BY**: `contexts/ordering/order/internal/store/direct_refund_test.go` `TestGoodsRefundedDirectlyLeaveTheSoldCountOnce`

### Requirement: The seller sees a direct refund before shipping

`Order.direct_refunded_amount` SHALL carry the sum of the direct refunds. The order detail of the seller app SHALL show a warning with the amount and a line
"Đã hoàn trực tiếp" below the total when it is above 0, and neither when it is 0.

#### Scenario: Direct refund: The seller reads the refunded amount on the order
- **WHEN** a seller opens an order with a direct refund of 200000
- **THEN** a warning and the price summary name 200000
- **AND** an order without a direct refund shows neither
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderDetailView.test.tsx` `shows a direct refund above the order and in the summary`, `apps/seller/src/features/seller/OrderDetailView.test.tsx` `shows no refund when nothing was refunded directly`

#### Scenario: Direct refund: The refund reaches the seller, the buyer and the figures
- **GIVEN** a paid order of 2 units of 300000
- **WHEN** the seller refunds 300000 through the API
- **THEN** the seller's revenue reads 300000 with 2 units and 1 order, the order carries the refund, and the buyer has one "Đơn hàng đã được hoàn tiền" notification
- **AND** a return above what is left is refused
- **VERIFIED BY**: `e2e/tests/e2e/features/order/direct_refund.feature` `Direct refund: The refund reaches the seller, the buyer and the figures`
