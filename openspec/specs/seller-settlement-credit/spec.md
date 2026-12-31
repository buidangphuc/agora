# seller-settlement-credit Specification

## Purpose
Defines how a seller is credited for a paid order: once, durably, only for an order that actually became paid, and
with ledger rows the store itself keeps unique and sign-consistent.

## Requirements

### Requirement: A paid order credits its seller exactly once

When an order becomes `Paid`, `payment` SHALL append exactly one `ORDER_SETTLEMENT` ledger entry with status
`COMPLETED` for the order's seller, referencing the order's payment transaction. Its amount SHALL be the amount of
that payment transaction plus its `xu_amount` plus the `platform_discount_amount` carried by the `OrderPaidEvent` (the
platform funds xu and the platform voucher), and SHALL be the first two alone when the event carries no price breakdown.
A sum of 0 SHALL write no entry and SHALL NOT be an error. The
credit SHALL be driven by `order`'s `OrderPaidEvent` on `order.events`, not by the payment RPC, so it appears
asynchronously after the payment succeeds. Paying an already paid order again, or settling one order concurrently
more than once, SHALL NOT add a second credit. `ProcessMockPayment` SHALL NOT write any ledger entry itself.

#### Scenario: Paying an order credits its seller with the paid amount

- **WHEN** a buyer pays a `Pending` order of 500000 with the mock payment, the order carries no platform voucher, and
  the order becomes `Paid`
- **THEN** within the settle window the seller's `ListLedgerEntries` through the gateway shows exactly one new
  `ORDER_SETTLEMENT` entry of +500000 with status `COMPLETED`
- **VERIFIED BY**: e2e `payment/plp_settlement_credit.feature::Paying an order credits its seller with the paid amount`

#### Scenario: A platform voucher is credited to the seller on top of the paid amount

- **WHEN** a buyer pays a `Pending` order with items 300000, shipping 30000, shop voucher 0 and platform voucher
  10000, so the payment is 320000, and the order becomes `Paid`
- **THEN** the seller's ledger has exactly one `ORDER_SETTLEMENT` entry of +330000 referencing the payment
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/breakdown_test.go` `TestConsumer_PlatformVoucherIsCreditedToTheSellerOnTopOfThePaidAmount`

#### Scenario: An event without the price breakdown credits the paid amount only

- **WHEN** an `OrderPaidEvent` published before the breakdown existed (fields 9-12 absent) is consumed for a payment
  of 320000
- **THEN** the seller's ledger has exactly one `ORDER_SETTLEMENT` entry of +320000
- **AND** it has no `COMMISSION` entry for that payment
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/breakdown_test.go` `TestConsumer_EventWithoutThePriceBreakdownCreditsThePaidAmountOnly`

#### Scenario: Paying an already paid order again does not credit twice

- **WHEN** the buyer calls the mock payment again for the same, already credited order
- **THEN** the call reports the order already paid, and after a later sentinel order of the same seller is credited
  the seller still has exactly one `ORDER_SETTLEMENT` entry for the first order's amount
- **VERIFIED BY**: `e2e/tests/e2e/features/payment/plp_settlement_credit.feature` `Paying an order credits its seller with the paid amount`

#### Scenario: Concurrent settlements of one order credit the seller once

- **WHEN** the buyer sends eight concurrent successful mock payments for one `Pending` order
- **THEN** the order is `Paid` and, after a sentinel order of the same seller is credited, the seller has exactly one
  `ORDER_SETTLEMENT` entry for that order
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestCommissionSettlement_ConcurrentSettlementsBookOneCommission`

### Requirement: Only an order that became paid credits its seller

A payment for an order `order` did not move to `Paid` SHALL NOT credit the seller. A payment attempted after the
order was cancelled is refused by `payment` (see `unpaid-order-payment`) and reads `CANCELLED`.

#### Scenario: A late payment for a cancelled order does not credit the seller

- **WHEN** a buyer opens a payment for a `Pending` order, cancels the order, and then pays it with the mock payment
- **THEN** the payment call fails with `failed_precondition`, the order stays `Cancelled`, the payment reads
  `CANCELLED`, and after a sentinel order of the same seller is credited the seller's ledger has no entry for the
  cancelled order's amount and the balance equals the sentinel's amount

### Requirement: Settlement credits survive redelivery, restarts and poison records

The credit consumer SHALL be at-least-once and idempotent. It SHALL commit a record's offset only after the credit is
written or the record is parked on the dead-letter topic `order.events.payment-settlement.dlq`, so a record not yet
committed is processed after a restart. A redelivered or replayed `OrderPaidEvent` SHALL leave the ledger unchanged.
A record that can never be applied SHALL be parked on the dead-letter topic without blocking later records. The
consumer SHALL ignore every event type on `order.events` other than `OrderPaidEvent`, `OrderPlaced` of an order that
needs no payment (see `xu-settlement`), `OrderCompleted` (see `cod-platform-share`), `OrderReturnsClosed` (see
`seller-payout-holdback`) and `UndoDecided` (see `undo-booking`).

#### Scenario: Replaying a paid-order event does not credit again

- **WHEN** a seller has been credited for a paid order and that order's `OrderPaidEvent` record is produced to
  `order.events` again, byte for byte
- **THEN** after a sentinel order of the same seller is credited, the seller has exactly one `ORDER_SETTLEMENT` entry
  for the replayed order
- **AND** the balance equals the two orders' amounts
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/settlement_test.go` `TestConsumer_CreditsOnceAndRedeliveryIsNoop`

#### Scenario: Re-consuming order events after a restart does not credit again

- **WHEN** a seller has been credited for two paid orders, `payment` is stopped, its consumer group is moved
  back to before those orders' events, and `payment` is started again
- **THEN** once the group has caught up, the seller's ledger entries and balance are unchanged
- **AND** an order the seller is paid for after the restart is credited once
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestCommissionSettlement_RedeliveredEventBooksNoSecondCommission`

#### Scenario: A malformed order event is dead-lettered and later credits still apply

- **WHEN** a record whose value is not a valid event envelope is produced to `order.events`, followed by a paid order
- **THEN** the malformed record appears on `order.events.payment-settlement.dlq`
- **AND** the paid order's seller is credited once
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/settlement_test.go` `TestConsumer_PoisonRecordsGoToDLQAfterOneAttempt`

#### Scenario: A shipped-order event does not touch the ledger

- **WHEN** a credited order is shipped by its seller, so an `OrderShipped` event follows on `order.events`
- **THEN** after a sentinel order of the same seller is credited, the seller's ledger holds only the two settlement
  credits
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/settlement_test.go` `TestConsumer_IgnoresOrderShipped`

### Requirement: The ledger store keeps settlement and refund rows unique and sign-consistent

The `payment` ledger store SHALL refuse a second entry of the same type with the same reference, an
`ORDER_SETTLEMENT` entry that is not positive, a `REFUND_DEDUCTION` entry that is not negative, a `PAYOUT` entry that
is not negative unless it is a `REJECTED` reversal, and any new `ORDER_SETTLEMENT` or `REFUND_DEDUCTION` entry without
a reference. Entries written before this rule (without a reference) SHALL remain readable and count in the balance.

#### Scenario: The ledger store refuses a second settlement credit for one payment

- **WHEN** a second `ORDER_SETTLEMENT` row with the reference of an already credited payment is inserted directly
  into `payment`'s database
- **THEN** the insert fails with a unique violation and the seller's balance through the gateway is unchanged
- **VERIFIED BY**: `contexts/payment/payment/internal/store/settlement_test.go` `TestLedgerStoreRejectsInvalidRows_Postgres`

#### Scenario: The ledger store refuses a settlement credit that is not positive

- **WHEN** an `ORDER_SETTLEMENT` row of -1 with a fresh reference is inserted directly into `payment`'s database
- **THEN** the insert fails with a check violation
- **VERIFIED BY**: `contexts/payment/payment/internal/store/settlement_test.go` `TestLedgerStoreRejectsInvalidRows_Postgres`

#### Scenario: The ledger store refuses a refund deduction without a reference

- **WHEN** a `REFUND_DEDUCTION` row of -1 without a reference is inserted directly into `payment`'s database
- **THEN** the insert fails with a check violation
- **VERIFIED BY**: `contexts/payment/payment/internal/store/settlement_test.go` `TestLedgerStoreRejectsInvalidRows_Postgres`
