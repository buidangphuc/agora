## ADDED Requirements

### Requirement: Payment errors map to gRPC codes through one table

Handlers SHALL return errors through `grpcx.Status` with one `ErrorTable`. A sentinel for a missing row SHALL map to `NotFound`, a duplicate key (a sentinel or SQLSTATE 23505) to `AlreadyExists`, a refused state to `FailedPrecondition`, a refused caller to `PermissionDenied` and an invalid argument to `InvalidArgument`. `context.Canceled` SHALL map to `Canceled` and `context.DeadlineExceeded` to `DeadlineExceeded`. Any other error SHALL return `Internal` with the message `internal error`, with no driver or upstream text in the response.

#### Scenario: A unique-key violation is AlreadyExists
- **WHEN** the store returns a Postgres error with SQLSTATE 23505 to a handler
- **THEN** the call fails with `already_exists`
- **VERIFIED BY**: `payment` `internal/rpc` `TestUniqueViolationIsAlreadyExists`

#### Scenario: A cancelled or timed-out call keeps its code
- **WHEN** the store returns `context.Canceled`, and in another call `context.DeadlineExceeded`
- **THEN** the calls fail with `canceled` and `deadline_exceeded`
- **VERIFIED BY**: `payment` `internal/rpc` `TestContextErrorsKeepTheirCodes`

#### Scenario: An unexpected error is not echoed
- **WHEN** the store returns an error whose text contains `password=secret`
- **THEN** the call fails with `internal` and message `internal error`, and the response does not contain `password=secret`
- **VERIFIED BY**: `payment` `internal/rpc` `TestInternalErrorsAreNotEchoed`

## MODIFIED Requirements

### Requirement: The settlement consumer runs on the SDK consume loop

The consumer of `order.events` SHALL use `consume.Consumer` with group `payment.settlement`, dead-letter topic `order.events.payment-settlement.dlq` and `kgo.ConsumeResetOffset(AtEnd)` for a new group. It SHALL credit the seller on `OrderPaidEvent`, settle the payment of an order that needs none on `OrderPlaced`, write the platform share of a cash order on `OrderCompleted`, release the money of an order on `OrderReturnsClosed`, book a decided undo on `UndoDecided` (`undo-booking`), and ignore every other type, `OrderCancelled` included. A malformed or unappliable record SHALL be wrapped with `consume.Permanent` and parked on the dead-letter topic without retries and without blocking later records. A transient error SHALL be retried with backoff for a budget of 25 seconds counted from the record's first failure (`RetryBudget` 25 s, no `MaxAttempts`) and then parked; the loop SHALL poll one record at a time (`MaxPollRecords` 1), so one poll takes at most the budget plus one handler call, under the 60 second group rebalance timeout. Logs SHALL carry the key fingerprint (`key_fp`) and never the raw record key.

#### Scenario: A paid-order event credits once and a redelivery changes nothing
- **WHEN** the same `OrderPaidEvent` record is handled twice
- **THEN** the seller has exactly 1 `ORDER_SETTLEMENT` entry for the order and the balance equals the order amount
- **VERIFIED BY**: `payment` `internal/settlement` `TestConsumer_CreditsOnceAndRedeliveryIsNoop`

#### Scenario: A cancelled paid order is refunded once
- **WHEN** the undo of a paid cancel is handled twice, with `OrderCancelled` of the same order after it
- **THEN** the payment reads refunded in full once and the seller has exactly 1 `REFUND_DEDUCTION` entry for it
- **VERIFIED BY**: `payment` `internal/settlement` `TestCancel_RedeliveredIsNoop`

#### Scenario: A cancelled pending order voids its unpaid transaction
- **WHEN** the undo of an unpaid cancel (channel NONE) is handled for an order that has a PENDING transaction
- **THEN** the transaction reads CANCELLED and no refund is recorded
- **VERIFIED BY**: `payment` `internal/settlement` `TestCancelledPendingVoidsPendingTransaction`

#### Scenario: A return refund is applied once
- **WHEN** the undo of a return is handled twice
- **THEN** the payment's refunded amount increases once by the value of the undo
- **VERIFIED BY**: `payment` `internal/settlement` `TestReturnUndo_RefundsOnceAndRedeliveryIsNoop`

#### Scenario: A paid-order event naming another seller's items is parked
- **WHEN** an `OrderPaidEvent` has line items of more than one seller, or an item without a seller id
- **THEN** no seller is credited, the handler error wraps `consume.Permanent` and the record goes to the dead-letter topic after 1 attempt
- **VERIFIED BY**: `payment` `internal/settlement` `TestConsumer_MultiSellerOrderIsPermanent`

#### Scenario: A shipped-order event does not touch the ledger
- **WHEN** an `OrderShipped` record is handled
- **THEN** the handler returns nil and the ledger has 0 new entries
- **VERIFIED BY**: `payment` `internal/settlement` `TestConsumer_IgnoresOrderShipped`

#### Scenario: A malformed record is parked after one attempt
- **WHEN** a record whose value is not an `EventEnvelope` is handled
- **THEN** the handler error wraps `consume.Permanent`, the loop makes 1 attempt and the record is produced to `order.events.payment-settlement.dlq`
- **VERIFIED BY**: `payment` `internal/settlement` `TestConsumer_PoisonRecordsGoToDLQAfterOneAttempt`

#### Scenario: A transient database error is retried and then parked
- **WHEN** the ledger returns a transient error for every attempt of one record
- **THEN** the record is attempted at least twice, then produced to the dead-letter topic once the retry budget is spent, and the next record is processed
- **VERIFIED BY**: `payment` `internal/settlement` `TestConsumer_TransientErrorRetriedThenDLQ`

#### Scenario: The consumers retry by a 25 second budget one record per poll
- **WHEN** the settlement and erasure consumers are built
- **THEN** each has `RetryBudget` 25 seconds, `MaxPollRecords` 1 and no `MaxAttempts`, and one poll takes at most the budget plus one handler call, under 60 seconds
- **VERIFIED BY**: `payment` `internal/app` `TestConsumersRetryByA25sBudgetOnePollRecord`

#### Scenario: A dead-letter outage commits nothing
- **WHEN** the dead-letter produce fails for a poison record
- **THEN** the offset of that record is not committed and a later record is not committed before it
- **VERIFIED BY**: `payment` `internal/settlement` `TestConsumer_DLQOutageCommitsNothingLater`

#### Scenario: Logs carry a key fingerprint and never the raw key
- **WHEN** a record with key `order-123` fails and is parked
- **THEN** the log output contains a `key_fp` attribute and does not contain `order-123`
- **VERIFIED BY**: `payment` `internal/settlement` `TestConsumerLogsKeyFingerprintNotKey`

#### Scenario: A new group starts at the latest offset
- **WHEN** the consumer client is built for a group with no committed offset
- **THEN** the client's reset offset is the end of the log
- **VERIFIED BY**: `payment` `internal/app` `TestNewConsumerGroupStartsAtLatestOffset`

## REMOVED Requirements

### Requirement: Admin refunds are audited through the SDK audit gate

**Reason**: `payment` has no refund call any more.

**Migration**: `goodwill-refunds` holds the rule for `CreateGoodwillRefund` in `order`. The audit gate of `payment` stays for payouts and provider refunds (`finance-staff-access`).

### Requirement: Service errors map to gRPC codes through one table

**Reason**: No call refunds an amount, so the refusal of a refund above the remainder is gone.

**Migration**: "Payment errors map to gRPC codes through one table" of this capability.
