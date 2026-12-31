## MODIFIED Requirements

### Requirement: Cancel and refund events name the sale they correct

`order` SHALL write into `UndoDecided` the lines of the order, in the form of `OrderPaidEvent`, the paid time of the order when it was paid online, the goods paid and the goods and the shipping undone after it. `OrderCancelled` SHALL carry the lines and the paid time too, as the fact about the order. The values SHALL be read under the order row lock, so concurrent undos of one order carry different sums.

#### Scenario: Net order facts: A cancelled paid order names its lines and its sale time
- **WHEN** a paid order with two lines is cancelled
- **THEN** its `UndoDecided` and its `OrderCancelled` row carry both lines with seller, listing, variant, quantity and unit price, and `sale_paid_at` and `paid_at` equal the paid time and not the cancel time
- **VERIFIED BY**: `contexts/ordering/order/internal/events/net_facts_test.go` `TestCancelledPaidOrderNamesItsLinesAndSaleTime`

#### Scenario: Net order facts: An order cancelled without a payment has no sale time
- **WHEN** an unpaid order is cancelled
- **THEN** its `OrderCancelled` row has `previous_status` PENDING, and the paid time is set in neither event
- **VERIFIED BY**: `contexts/ordering/order/internal/events/net_facts_test.go` `TestCancelledUnpaidOrderHasNoSaleTime`

#### Scenario: Net order facts: Two returns of one order carry the running refund
- **GIVEN** a paid order of 535000 with 35000 shipping and two approved returns of 200000 and 300000
- **WHEN** both are refunded, one after the other
- **THEN** the undos carry `goods_paid` 500000, `goods_undone` 200000 and then 500000, the lines and the paid time of the order
- **VERIFIED BY**: `contexts/ordering/order/internal/events/net_facts_test.go` `TestRefundedReturnsCarryTheRunningRefund`

#### Scenario: Net order facts: Concurrent refunds never carry the same sum
- **WHEN** two approved returns of 200000 and 300000 of one order are refunded at the same time
- **THEN** one undo has a `goods_undone` of its own amount and the other one of 500000
- **VERIFIED BY**: `contexts/ordering/order/internal/events/net_facts_test.go` `TestConcurrentRefundsCarryDifferentSums`
