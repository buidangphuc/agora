## ADDED Requirements

### Requirement: Every applied refund is announced once

`payment` SHALL write one `PaymentRefunded` (payment id, order id, refund key, source, requested amount, applied amount, refunded total of the payment, time) to
its outbox for `payment.events` in the transaction that applies a refund of more than 0, whatever its source. The row SHALL have the
aggregate of `PaymentSettled`, the order id, so both leave in the order they were written. A replay of a refund and a refund with an applied amount of 0 SHALL
write none. The event SHALL carry no buyer id and no reason.

#### Scenario: Direct refund: A refund and its replay are announced once
- **WHEN** a paid payment of 500000 is refunded 200000 and the same refund id is sent again
- **THEN** the outbox holds one `PaymentRefunded` with amount 200000, refunded total 200000, source `SELLER_OR_ADMIN` and the order id as its key
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_outbox_pg_test.go` `TestARefundAndItsReplayAreAnnouncedOnce`

#### Scenario: Direct refund: A refund that cannot be announced is not applied
- **WHEN** the outbox row of a refund cannot be written
- **THEN** the call fails, and no refund, no deduction and no outbox row exist
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_outbox_pg_test.go` `TestARefundThatCannotBeAnnouncedIsNotApplied`

#### Scenario: Direct refund: A return refund that finds nothing left is not announced
- **WHEN** a return asks for 100000 of a payment that is fully refunded
- **THEN** its refund is recorded with 0 and no `PaymentRefunded` is written for it
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_outbox_pg_test.go` `TestARefundOfNothingIsNotAnnounced`

#### Scenario: Direct refund: The settlement leaves before the refund
- **WHEN** a payment is settled and refunded before the relayer runs
- **THEN** `payment.events` receives `PaymentSettled` and then `PaymentRefunded`, both with the order id as key
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_outbox_pg_test.go` `TestTheSettlementLeavesBeforeTheRefund`

#### Scenario: Direct refund: The running service announces refunds
- **WHEN** the started `payment` service refunds a payment
- **THEN** its outbox holds the `PaymentRefunded` of that refund
- **VERIFIED BY**: `contexts/payment/payment/internal/app/refund_wiring_test.go` `TestTheRunningServiceAnnouncesARefund`
