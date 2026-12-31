# payment-cumulative-refunds Specification

## Purpose
Defines how one payment is refunded in several parts. Each refund is identified by its own id and applied at most
once. The cumulative refunded amount never exceeds the payment amount. The payment shows the buyer, the seller and
admins what was refunded and by which refund.

## Requirements

### Requirement: A payment can be refunded several times up to its amount

`RefundPayment` SHALL accept a refund of a payment whose status is `PAID` or `PARTIALLY_REFUNDED` when the requested
amount is positive and at most the refundable remainder (the payment amount minus its cumulative refunded amount).
After an accepted refund, the payment's refunded amount SHALL grow by the refund's amount. Its status SHALL be
`PARTIALLY_REFUNDED` while the refunded amount is below the payment amount and `REFUNDED` once they are equal.

A refund of a `REFUNDED` payment, or one above the remainder, SHALL fail with `FAILED_PRECONDITION` and write nothing.
The message for an amount above the remainder SHALL be `refund amount exceeds the refundable remainder`. The
refunded amount SHALL never exceed the payment amount, including under concurrent refunds by any path (seller or
staff calls, returns, cancellation).

#### Scenario: Two partial refunds leave the payment partially refunded and then refunded

- **WHEN** the seller of a paid order of 500000 refunds 200000 and then 300000 through the gateway, each with its own
  refund id
- **THEN** after the first refund the payment reads `PARTIALLY_REFUNDED` with a refunded amount of 200000
- **AND** after the second it reads `REFUNDED` with a refunded amount of 500000

#### Scenario: A refund above the remainder is refused and writes nothing

- **WHEN** 200000 of a paid order of 500000 has been refunded and the seller refunds 300001 with a fresh refund id
- **THEN** the call fails with `FAILED_PRECONDITION` and message `refund amount exceeds the refundable remainder`
- **AND** the payment still reads `PARTIALLY_REFUNDED` with a refunded amount of 200000 and one refund
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_test.go` `TestApplyRefund_AboveRemainderWritesNothing`

#### Scenario: Two partial refunds racing near the cap cannot over-refund

- **WHEN** 300000 of a credited payment of 500000 has been refunded and the seller sends two concurrent refunds of
  150000 with different refund ids
- **THEN** exactly one succeeds and the other fails with `FAILED_PRECONDITION`
- **AND** the payment reads `PARTIALLY_REFUNDED` with a refunded amount of 450000
- **AND** the seller has exactly two `REFUND_DEDUCTION` entries for the payment, -300000 and -150000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_test.go` `TestApplyRefund_ConcurrentNearTheCap`

#### Scenario: Concurrent refunds with their own ids refund at most the payment amount

- **WHEN** the seller of a credited payment of 500000 sends eight concurrent refunds of 125000, each with its own
  refund id
- **THEN** exactly four succeed and the other four fail with `FAILED_PRECONDITION`
- **AND** the payment reads `REFUNDED` with a refunded amount of 500000 and four refunds
- **AND** the seller has exactly four `REFUND_DEDUCTION` entries of -125000, each referencing one of the successful
  refunds
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_test.go` `TestApplyRefund_ConcurrentDistinctKeysCapAtAmount`

### Requirement: A refunded payment can never be paid again

A payment that is `PARTIALLY_REFUNDED` or `REFUNDED` SHALL NOT be settled again by `ProcessMockPayment`, whether
the simulated outcome is success or failure. The call SHALL fail with `FAILED_PRECONDITION` and the message
`payment has been refunded; it cannot be paid again`, and the payment's status, refunded amount and refunds SHALL be
unchanged. (Re-settling would reopen it to further refunds of money already returned.)

#### Scenario: A refunded payment cannot be paid again

- **WHEN** a credited 500000 payment has been partly refunded by 200000 and its buyer calls the mock payment again
  for the same order through the gateway
- **THEN** the call fails with `FAILED_PRECONDITION` and the message `payment has been refunded; it cannot be paid
  again`
- **AND** the payment still reads `PARTIALLY_REFUNDED` with a refunded amount of 200000

### Requirement: Each refund is identified by its refund id and applied once

`RefundPayment` SHALL require a `refund_id` of 1 to 64 characters drawn from letters, digits, `.`, `_`, `:` and `-`. A
missing or invalid id SHALL fail with `INVALID_ARGUMENT` and write nothing.

The refund id SHALL be the refund's idempotency key. A call that repeats a refund id already applied to the same
payment with the same amount SHALL succeed, return the payment's current state and write nothing more. A refund id
already used for a different payment or a different amount SHALL fail with `ALREADY_EXISTS` and write nothing.
Concurrent calls with the same refund id SHALL apply the refund once.

Refunds that `payment` applies on its own SHALL use ids derived from their source, so a redelivered fact maps to
the same refund:

- `return:<return_id>` for a return.
- `cancel:<order_id>` for a cancellation.

#### Scenario: Retrying a refund with the same refund id refunds once

- **WHEN** the seller of a credited paid order of 500000 refunds 200000 with refund id R and then sends the same call
  again
- **THEN** both calls succeed
- **AND** the payment reads `PARTIALLY_REFUNDED` with a refunded amount of 200000 and one refund
- **AND** the seller has exactly one `REFUND_DEDUCTION` of -200000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_test.go` `TestApplyRefund_ReplayAndConflict`

#### Scenario: Reusing a refund id for a different amount is refused

- **WHEN** a refund of 200000 with refund id R was applied and the seller refunds 100000 of the same payment with
  refund id R
- **THEN** the call fails with `ALREADY_EXISTS`
- **AND** the payment's refunded amount stays 200000
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/refund_rpc_test.go` `TestRefundPayment_ErrorCodes`

#### Scenario: A refund without a refund id is refused

- **WHEN** the seller of a paid order refunds 100000 without a refund id
- **THEN** the call fails with `INVALID_ARGUMENT`
- **AND** the payment reads `PAID` with no refund
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/refund_rpc_test.go` `TestRefundPayment_ErrorCodes`

### Requirement: The payment reports what was refunded and by which refund

Every `PaymentTransaction` returned by `GetPayment` and `RefundPayment` SHALL carry its cumulative `refunded_amount`
and its refunds, oldest first. Each refund SHALL carry:

- its id;
- its source (`SELLER_OR_ADMIN`, `RETURN`, `ORDER_CANCEL` or `LEGACY`);
- its source id: the refund id given by the caller, the return id, the order id, or the payment id;
- the requested amount and the applied amount;
- its reason;
- its creation time.

`ListLedgerEntries` SHALL carry each entry's reference: the payment id for an `ORDER_SETTLEMENT`, the refund id for a
`REFUND_DEDUCTION`, and empty for a payout.

#### Scenario: A partially refunded payment lists its refunds through the gateway

- **WHEN** the seller of a paid order of 500000 refunds 200000 with refund id R1 and reason `damaged`, and 100000
  with refund id R2
- **THEN** the buyer's `GetPayment` through the gateway reads `PARTIALLY_REFUNDED` with a refunded amount of 300000
- **AND** it lists two refunds in that order, each with source `SELLER_OR_ADMIN`, source ids R1 and R2, and requested
  and applied amounts of 200000 and 100000
- **AND** the first refund has reason `damaged`

#### Scenario: The seller's ledger entries name the refund each deduction belongs to

- **WHEN** a credited payment of 500000 has two refunds, R1 of 200000 and R2 of 100000
- **THEN** the seller's `ListLedgerEntries` shows the `ORDER_SETTLEMENT` referencing the payment id
- **AND** it shows two `REFUND_DEDUCTION` entries whose references are the two refunds' ids

### Requirement: The order's seller can read the order's payment

`GetPayment` SHALL return the payment to three callers:

- the order's buyer;
- the order's seller, as reported by `order`;
- a principal of type user with `payment.view`.

Every other caller SHALL get `PERMISSION_DENIED`.

#### Scenario: The order's seller reads the payment of their order

- **WHEN** the seller of a paid order calls `GetPayment` with the order id through the gateway
- **THEN** the call returns the order's payment with its status, refunded amount and refunds
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payment_refunds_test.go` `TestAPaymentListsItsRefundsWithFixedReasons`

#### Scenario: Another seller cannot read the payment of an order

- **WHEN** a seller who does not sell the order calls `GetPayment` with that order's id through the gateway
- **THEN** the call fails with `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/payment_refunds_test.go` `TestAPaymentListsItsRefundsWithFixedReasons`

### Requirement: A refund goes back through the provider that took the money

A refund with a positive applied amount of a payment that a provider receipt settled SHALL write one provider refund in the same transaction, with the refund id as its id. A payment without a receipt SHALL get none. Every row of unmatched money SHALL get one provider refund in the transaction that writes it, without a refund of the payment and without a seller entry. The provider refunds of one receipt SHALL never exceed its amount; a refund above it SHALL fail and write nothing. Each `PaymentRefund` SHALL carry the status of its provider refund.

#### Scenario: Provider refund: a refund goes back once and the payment shows it
- **WHEN** a return of 120000 of an online payment of 300000 is refunded twice by redelivery, and the order is then cancelled
- **THEN** the provider gets one refund of 120000 and one of 180000, and both read SUCCEEDED on the payment
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestARefundOfAnOnlinePaymentGoesBackThroughTheProvider`; `e2e/tests/e2e/features/payment/provider_refund.feature` `Provider refund: a cancelled paid order is sent back`

#### Scenario: Provider refund: a payment without a receipt has no provider refund
- **WHEN** a payment that no provider receipt settled is refunded
- **THEN** the refund is recorded and no provider refund exists
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestARefundOfAPaymentWithoutAReceiptStaysInTheLedger`

#### Scenario: Provider refund: money that fits no order goes back in full
- **WHEN** a buyer pays 1700 for two orders of which one of 700 was cancelled, and then pays the same attempt again
- **THEN** 700 and 1700 go back through the provider, the paid order keeps its payment and has no refund
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestMoneyThatFitsNoOrderGoesBackInFull`; `contexts/payment/payment/internal/rpc/provider_refund_test.go` `TestASecondPaymentIsListedAsReturnedAndTheOrderStaysPaid`

#### Scenario: Provider refund: refunds never exceed the received amount
- **WHEN** 12 refunds of 900 for the two orders of a receipt of 5000 run in parallel, and then a payment row claims more than was received
- **THEN** the provider refunds add up to 5000, and the refund above it is refused and writes nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestRefundsOfOneReceiptStayWithinTheReceivedAmount`

### Requirement: A provider refund is sent once and followed until it arrives

The service SHALL send a due refund outside a database transaction, under the same id on every try. It SHALL store the refund as SENT before it calls the provider, and SHALL ask the provider about a SENT refund before it sends it again. A refund that failed SHALL be tried again after waits that double up to `PAYMENT_REFUND_MAX_WAIT`. After 10 failed tries the refund SHALL be FAILED and SHALL NOT be sent until a member with `refund.decide` decides.

#### Scenario: Provider refund: a timeout after the provider paid refunds once
- **WHEN** the provider pays a refund but its answer times out
- **THEN** the next try asks the provider, finds the payment, and sends nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestATimeoutAfterTheProviderPaidRefundsOnce`

#### Scenario: Provider refund: two replicas send a refund once
- **WHEN** 10 sweeps of two replicas run at the same time with one due refund
- **THEN** the provider receives it once
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestTwoReplicasSendARefundOnce`

#### Scenario: Provider refund: a failed refund waits for an admin
- **WHEN** the provider refuses a refund 10 times and a member with `refund.decide` then sends it again
- **THEN** it reads FAILED and is not sent in between, and succeeds after the retry
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestAFailedRefundWaitsForAnAdminAndSucceedsAfterARetry`; `contexts/payment/payment/internal/rpc/provider_refund_test.go` `TestTheAuditTargetOfLooseMoneyFitsTheAuditLog`; `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestASellerRefundThatTheProviderRefusesFailsAfterTenTriesAndSucceedsAfterARetry`

### Requirement: Paying a refund by hand asks the provider first

Only a FAILED refund SHALL be decided. Recording a payment by hand SHALL need a note of at most 200 characters and SHALL ask the provider first: when the provider paid or is paying, the call SHALL fail with the reason `REFUND_ALREADY_PAID` and the refund SHALL follow the provider; when the provider does not answer, the call SHALL fail with `UNAVAILABLE` and change nothing. A refund paid by hand SHALL never be sent again.

#### Scenario: Provider refund: a refund paid by hand is never sent again
- **WHEN** a member with `refund.decide` records a FAILED refund as paid by hand with a note
- **THEN** it reads SUCCEEDED and paid by hand, and later sweeps send nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestARefundPaidByHandIsNeverSentAgain`

#### Scenario: Provider refund: paying by hand is refused when the provider already paid
- **WHEN** the provider paid a FAILED refund after all and a member with `refund.decide` records a payment by hand
- **THEN** the call fails with `REFUND_ALREADY_PAID` and the refund reads SUCCEEDED, not paid by hand
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestPayingByHandIsRefusedWhenTheProviderAlreadyPaid`

#### Scenario: Provider refund: paying by hand waits for an answer of the provider
- **WHEN** the provider does not answer the question
- **THEN** the call fails with `UNAVAILABLE` and the refund stays FAILED
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestPayingByHandWaitsForAnAnswerOfTheProvider`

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
