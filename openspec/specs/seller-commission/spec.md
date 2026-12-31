# seller-commission Specification

## Purpose
Defines how `payment` books a commission against the seller when an order settles, returns it proportionally on refunds, keeps commission ledger rows unique and sign-consistent, and lets a seller read gross, commission and net of a settled order.

## Requirements

### Requirement: The commission rate is configured and validated at startup

`payment` SHALL read the commission rate from `COMMISSION_RATE_BPS` (integer basis points, default 500, valid
0 to 3000, 0 disables commission). Any other value, including a non-integer, SHALL make `payment` refuse to start
with an error naming the key. The key SHALL be documented in the README and `.env.example`. A rate change SHALL affect
only orders settled afterwards.

#### Scenario: An invalid rate refuses to start

- **WHEN** the `payment` image is started with `COMMISSION_RATE_BPS=-1`, `3001`, `abc` or `5.5`
- **THEN** each container exits non-zero and its log names `COMMISSION_RATE_BPS`
- **VERIFIED BY**: `contexts/payment/payment/internal/config/config_test.go` `TestCommissionRateInvalidRefusesStart`

#### Scenario: The boundary rates are accepted

- **WHEN** `payment` is started with `COMMISSION_RATE_BPS=0` and with `3000`
- **THEN** it starts, and with 3000 an order of items_subtotal 100000 books a `COMMISSION` of -30000
- **VERIFIED BY**: `contexts/payment/payment/internal/config/config_test.go` `TestCommissionRateBoundariesAccepted`

#### Scenario: A rate change does not alter earlier orders

- **WHEN** an order is settled at 500 bps, `payment` is restarted with 1000 bps, and the earlier order is
  refunded in full
- **THEN** the reversal equals the original commission and `GetOrderSettlement` for it reports
  `commission_rate_bps` 500
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_RateChangeDoesNotAlterEarlierOrders`

### Requirement: A seller reads gross, commission and net of a settled order

`PaymentService.GetOrderSettlement` SHALL return, for an order whose sale is in the ledger: `credited`, `commission` (positive VND, 0 when none), `commission_reversed`, `refund_deducted`, `platform_voucher_clawback` and `xu_clawback` (each a positive sum over the undos of the order, 0 when none), `compensation` (what Agora paid the seller back for undos that it bears, less what it took back), `commission_rate_bps` (the rate kept with the sale) and `net = credited - commission + commission_reversed - refund_deducted - platform_voucher_clawback - xu_clawback + compensation`. The net SHALL be the sum of the entries of the seller for the order. It SHALL be callable by the seller the credit belongs to and by a user with `wallet.view`. It SHALL return
`NOT_FOUND` for any other caller, for an unknown order, and for an order that is not settled (unpaid, cancelled before
payment, or paid but not yet credited). An empty `order_id` SHALL return `INVALID_ARGUMENT`. `gateway` SHALL
forward it with the caller's credentials and reject an unauthenticated call with `UNAUTHENTICATED`. The call SHALL
write nothing.

#### Scenario: The seller reads the breakdown of a settled order

- **WHEN** the seller of the order of 310000 with a 14000 commission and no refunds calls `GetOrderSettlement` through
  the gateway
- **THEN** the response is credited 310000, commission 14000, commission_reversed 0, refund_deducted 0, net 296000,
  commission_rate_bps 500
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_SellerReadsTheBreakdownOfASettledOrder`

#### Scenario: The breakdown reflects a partial refund

- **WHEN** the same order has been refunded 124000 and the seller calls it again
- **THEN** commission_reversed is 5600, refund_deducted is 124000 and net is 177600
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_BreakdownReflectsAPartialRefund`

#### Scenario: An order settled without commission reports zero commission

- **WHEN** the seller calls it for an order of 320000 that was settled at a rate of 0 bps
- **THEN** credited is 320000, commission 0, commission_rate_bps 0 and net 320000
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_OrderSettledWithoutCommissionReportsZeroCommission`

#### Scenario: Another seller gets NOT_FOUND

- **WHEN** a different seller calls it for that order
- **THEN** the call fails with `NOT_FOUND`, the same as for an unknown order id
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_AnotherSellerAndABuyerGetNotFound`

#### Scenario: A buyer gets NOT_FOUND

- **WHEN** the buyer of the order calls it
- **THEN** the call fails with `NOT_FOUND`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_AnotherSellerAndABuyerGetNotFound`

#### Scenario: An admin can read any settlement

- **WHEN** a member with `wallet.view` calls it for that order
- **THEN** the response equals the seller's
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_AdminCanReadAnySettlement`

#### Scenario: An unsettled order is not found

- **WHEN** the seller calls it for an order that is `Pending`, and for one whose payment was voided by cancellation
- **THEN** each call fails with `NOT_FOUND`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_UnsettledOrderIsNotFound`

#### Scenario: A missing order id is rejected

- **WHEN** the seller calls it with an empty `order_id`
- **THEN** the call fails with `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_MissingOrderIDIsRejected`

#### Scenario: An unauthenticated call is refused

- **WHEN** the gateway receives the call without a token
- **THEN** it responds `UNAUTHENTICATED` and `payment` receives no request
- **VERIFIED BY**: `edge/gateway/internal/edge/payment_settlement_test.go` `TestGetOrderSettlementUnauthenticatedIsRefused`

#### Scenario: Reading the settlement writes nothing

- **WHEN** the seller calls it ten times in a row
- **THEN** the ledger entry count and the balance are unchanged
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_ReadingTheSettlementWritesNothing`

#### Scenario: The net of a fully refunded voucher order is zero
- **WHEN** an order paid 320000 with a platform voucher of 10000 (credited 330000) is refunded in full and the seller calls it
- **THEN** net is 0, `refund_deducted` is 320000 and `platform_voucher_clawback` is 10000
- **VERIFIED BY**: `payment` `internal/rpc` `TestGetOrderSettlement_NetIncludesPlatformVoucherClawback`

#### Scenario: An order without a platform voucher reports zero clawback
- **WHEN** the seller calls it for an order paid with no platform voucher and refunded in part
- **THEN** `platform_voucher_clawback` is 0
- **VERIFIED BY**: `payment` `internal/rpc` `TestGetOrderSettlement_NoVoucherReportsZeroClawback`

#### Scenario: A compensation counts in the net

- **WHEN** the seller of the worked order reads it after a goodwill refund of 20000 that Agora bears
- **THEN** `refund_deducted` is 18276, `xu_clawback` 1724, `platform_voucher_clawback` 2518, `commission_reversed` 1125, `compensation` 21393 and `net` 456650
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestTheSettlementNamesTheCompensation`

### Requirement: Commission goes back with the goods of an undo

For every booked undo of an order whose sale was credited with a commission, `payment` SHALL give back the commission that belongs to the goods of that undo, in the same batch as the rest of the undo, shown as one `COMMISSION_REVERSAL` with the undo id as reference. The amount SHALL be the difference of two cumulative shares, by the sums that `UndoDecided` names (`undo-booking`), so it SHALL NOT depend on which undos were booked before. The computation SHALL use integer arithmetic only. The sum over all undos SHALL never exceed the commission and SHALL be exactly the commission once all goods are undone. No line SHALL be shown when the amount is 0, when the sale has no commission, or on a replay. An undo booked before the credit SHALL get its commission from the credit path.

#### Scenario: A 40% partial refund returns 40% of the commission

- **WHEN** 112000 of the goods of an order of 300000 with 280000 for goods and a 14000 commission is given back
- **THEN** the ledger has a `REFUND_DEDUCTION` of -112000 and a `COMMISSION_REVERSAL` of +5600 referencing the same
  refund key
- **AND** `GetOrderSettlement` reports `net` 179600
- **VERIFIED BY**: e2e `payment/psc_commission.feature::A 40% partial refund returns 40% of the commission`

#### Scenario: A full refund returns exactly the commission

- **WHEN** the same order is then refunded the remaining 168000 of the goods and 20000 of the shipping
- **THEN** a second `COMMISSION_REVERSAL` of +8400 is booked and the reversals total 14000
- **AND** the seller's balance for that order is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_FullRefundReturnsExactlyTheCommission`

#### Scenario: Cumulative rounding never exceeds the commission

- **WHEN** a payment of 310000 for goods with a 14000 commission is undone in 310 undos of 1000
- **THEN** the sum of `COMMISSION_REVERSAL` entries is exactly 14000 after the last refund
- **AND** no prefix of the sequence has booked more than `floor(14000 x goods undone / 310000)`
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_CumulativeRoundingNeverExceedsCommission`

#### Scenario: A tiny refund whose share rounds to zero books no reversal

- **WHEN** the same payment is refunded 1 VND once
- **THEN** a `REFUND_DEDUCTION` of -1 is booked and no `COMMISSION_REVERSAL` entry is written
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_TinyRefundBooksNoReversal`

#### Scenario: Cancelling a paid order returns the whole commission

- **WHEN** a credited order with a 14000 commission is cancelled from `Paid` and its undo is
  applied twice
- **THEN** exactly one `COMMISSION_REVERSAL` of +14000 exists and the order's net is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_CancellingPaidOrderReturnsWholeCommission`

#### Scenario: A refund that landed before the credit still gets its reversal

- **WHEN** an undo of 112000 of the goods is recorded for the payment of 300000 before its `OrderPaidEvent` is consumed, and the event is then
  consumed
- **THEN** the ledger has the credit, the commission, the deduction of -112000 and a reversal of +5600, once each
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_RefundBeforeCreditStillGetsItsReversal`

#### Scenario: A replayed refund writes no second reversal

- **WHEN** the `UndoDecided` event of an already applied refund is redelivered
- **THEN** the ledger entries and the balance are unchanged
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_ReplayedRefundWritesNoSecondReversal`

#### Scenario: A payment without commission is refunded without a reversal

- **WHEN** a payment that was credited at a rate of 0 bps is refunded in part
- **THEN** a `REFUND_DEDUCTION` is booked and no `COMMISSION_REVERSAL` entry exists for it
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_PaymentWithoutCommissionIsRefundedWithoutReversal`

#### Scenario: Concurrent refunds never reverse more than the commission

- **WHEN** eight concurrent refunds of 1/8 of a credited payment with a 14000 commission, each with its own refund
  key, are applied
- **THEN** the reversals sum to exactly 14000 and the payment reads `REFUNDED`
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_ConcurrentRefundsNeverReverseMoreThanTheCommission`

#### Scenario: The ledger reconciles after any order of events

- **WHEN** credit, commission, deduction and reversal events for a set of orders are applied in a shuffled order with
  duplicates
- **THEN** each seller's balance equals the sum of their ledger entries and equals, per order, the
  `net` reported by `GetOrderSettlement`
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_reconcile_test.go` `TestReconcile_LedgerReconcilesAfterAnyOrderOfEvents`

### Requirement: The sale of an order takes a commission from the seller

When `payment` settles an order from an `OrderPaidEvent` that carries the price breakdown, it SHALL book, in the
same batch as the credit, exactly one `COMMISSION` line
for the credited seller, referencing the order, of the amount
`-floor((base x rate_bps + 5000) / 10000)` in integer VND, where `base = items_subtotal - shop_discount_amount` and
`rate_bps` is the configured rate. Shipping and `platform_discount_amount` SHALL NOT be part of the base. The commission
SHALL be computed once per order on the full base. No `COMMISSION` entry SHALL be written when the amount is 0.
An event that carries no price breakdown SHALL be parked on the dead-letter topic with nothing written, because an undo could not be booked exactly against such a credit. A redelivered or replayed event SHALL NOT write a second
commission. An event whose breakdown is inconsistent (a negative value, or `shop_discount_amount` above
`items_subtotal`) SHALL be parked on the dead-letter topic with nothing written. The batch of the sale SHALL record the
rate applied.

#### Scenario: A paid order books 5% on subtotal minus shop voucher

- **WHEN** an order with items_subtotal 300000, shipping_fee 30000, shop_discount_amount 20000 and
  platform_discount_amount 0 (payment 310000) is settled at the default rate of 500 bps
- **THEN** the seller's ledger has one `ORDER_SETTLEMENT` of +310000 and one `COMMISSION` of -14000 referencing the
  same order, written in one batch
- **AND** the seller's balance grew by 296000
- **VERIFIED BY**: `contexts/ordering/order/internal/events/paid_breakdown_test.go` `TestPaidEventCarriesBreakdownShopVoucher`; `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestCommissionSettlement_BooksFivePercentOnSubtotalMinusShopVoucher`; `contexts/payment/payment/internal/settlement/breakdown_test.go` `TestConsumer_PlatformVoucherIsCreditedToTheSellerOnTopOfThePaidAmount`

#### Scenario: The platform voucher and shipping are outside the base

- **WHEN** an order with items_subtotal 300000, shipping_fee 30000, shop_discount_amount 0 and
  platform_discount_amount 10000 is settled at 500 bps
- **THEN** the `COMMISSION` entry is -15000
- **AND** the `ORDER_SETTLEMENT` entry is +330000
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/breakdown_test.go` `TestConsumer_CommissionBaseExcludesShippingAndThePlatformVoucher`, `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestCommissionSettlement_PlatformVoucherAndShippingOutsideBase`

#### Scenario: Commission rounds half up to whole VND

- **WHEN** an order with items_subtotal 100010 and shop_discount_amount 0 is settled at 500 bps, and another with
  items_subtotal 100001 at 500 bps
- **THEN** the first books a `COMMISSION` of -5001 and the second one of -5000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_math_test.go` `TestCommissionAmount_RoundsHalfUpToWholeVND`

#### Scenario: A redelivered paid event books no second commission

- **WHEN** the `OrderPaidEvent` of an already settled order is produced to `order.events` again, byte for byte
- **THEN** after a sentinel order of the same seller is settled, the seller has exactly one `COMMISSION` entry for the
  replayed order
- **AND** the balance equals the sum of the two orders' credits minus their commissions
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestCommissionSettlement_RedeliveredEventBooksNoSecondCommission`

#### Scenario: Concurrent settlements of one order book one commission

- **WHEN** the same `OrderPaidEvent` is handled by eight concurrent consumers
- **THEN** the ledger has exactly one `ORDER_SETTLEMENT` and one `COMMISSION` for that payment
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestCommissionSettlement_ConcurrentSettlementsBookOneCommission`

#### Scenario: An event without the breakdown is parked

- **WHEN** an `OrderPaidEvent` with fields 9-12 absent is consumed, followed by one with them
- **THEN** the first is on `order.events.payment-settlement.dlq` after one attempt and its seller has no entry, and the second is credited
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/breakdown_test.go` `TestAnEventWithoutTheBreakdownIsParked`

#### Scenario: A zero commission writes no row

- **WHEN** an order with items_subtotal 5 and shop_discount_amount 0 is settled at 500 bps, or any order at 0 bps
- **THEN** the ledger has no `COMMISSION` entry for it and the settlement credit is written
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestCommissionSettlement_ZeroCommissionWritesNoRow`

#### Scenario: An inconsistent breakdown is parked and writes nothing

- **WHEN** an `OrderPaidEvent` with shop_discount_amount 400000 above items_subtotal 300000 is produced to
  `order.events`
- **THEN** the record appears on `order.events.payment-settlement.dlq`
- **AND** the ledger has no entry for that order, and a later paid order of the same seller is settled normally
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/breakdown_test.go` `TestConsumer_InconsistentBreakdownIsParkedAndWritesNothing`

#### Scenario: A failed commission insert rolls back the credit

- **WHEN** the insert of the entries fails inside the settlement transaction
- **THEN** no `ORDER_SETTLEMENT` entry exists for that payment either
- **AND** the record is retried and, once the failure clears, both entries are written once
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestCommissionSettlement_FailedCommissionInsertRollsBackTheCredit`

#### Scenario: A client cannot set or forge a commission

- **WHEN** a seller or an admin calls any `PaymentService` method through the gateway
- **THEN** no request message carries a commission amount or rate, and a `COMMISSION` entry exists only for payments
  settled from `order.events`
- **AND** a direct call to `ChargeSellerFee` with a seller token is denied by `gateway` as not routed
- **VERIFIED BY**: `edge/gateway/internal/edge/payment_settlement_test.go` `TestChargeSellerFeeIsNotRoutedAtTheGateway`

#### Scenario: Commission adds at most 5 ms p95 to settlement

- **WHEN** 200 settlements with a breakdown and 200 without are run on the same local database in one run, median of
  3 runs
- **THEN** the p95 of `CreditSettlement` with commission exceeds the p95 without it by at most 5 ms
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_perf_test.go` `TestCommissionOverheadAtMostFiveMsP95`
