## MODIFIED Requirements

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
