## MODIFIED Requirements

### Requirement: Cancel and refund events name the sale they correct

`order` SHALL write into `OrderCancelled` the lines of the order, in the form of `OrderPaidEvent`, and the paid time of the order
when it was paid. It SHALL write into `ReturnRefunded` the lines, the paid time, `goods_amount` (what the buyer paid without
shipping, or the whole total when the shipping is not below it) and `cumulative_refunded_amount` (the sum of the REFUND_DECIDED returns
of the order after this one). The values SHALL be read in the transaction of the status change, for a refund under the order row
lock, so concurrent refunds of one order carry different sums.

#### Scenario: Net order facts: A cancelled paid order names its lines and its sale time
- **WHEN** a paid order with two lines is cancelled
- **THEN** its `OrderCancelled` row carries both lines with seller, listing, variant, quantity and unit price, and `paid_at` equals the paid time and not the cancel time
- **VERIFIED BY**: `contexts/ordering/order/internal/events/net_facts_test.go` `TestCancelledPaidOrderNamesItsLinesAndSaleTime`

#### Scenario: Net order facts: An order cancelled without a payment has no sale time
- **WHEN** an unpaid order is cancelled
- **THEN** its `OrderCancelled` row has `previous_status` PENDING and `paid_at` is not set
- **VERIFIED BY**: `contexts/ordering/order/internal/events/net_facts_test.go` `TestCancelledUnpaidOrderHasNoSaleTime`

#### Scenario: Net order facts: Two returns of one order carry the running refund
- **GIVEN** a paid order of 535000 with 35000 shipping and two approved returns of 200000 and 300000
- **WHEN** both are refunded, one after the other
- **THEN** the events carry `goods_amount` 500000, `cumulative_refunded_amount` 200000 and then 500000, the lines and the paid time of the order
- **VERIFIED BY**: `contexts/ordering/order/internal/events/net_facts_test.go` `TestRefundedReturnsCarryTheRunningRefund`

#### Scenario: Net order facts: Concurrent refunds never carry the same sum
- **WHEN** two approved returns of 200000 and 300000 of one order are refunded at the same time
- **THEN** one event carries its own amount and the other carries 500000
- **VERIFIED BY**: `contexts/ordering/order/internal/events/net_facts_test.go` `TestConcurrentRefundsCarryDifferentSums`
