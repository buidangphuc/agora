# payment-service-runtime Specification

## Purpose
Defines how `payment` starts, loads its settings, uses its dependencies, limits mock payments and reports health.

## Requirements

### Requirement: Mock payments are fixture data behind the payment-provider adapter

`payment` SHALL read mock settings only from `MOCK_DATA`, a comma-separated list of adapter names; the only known adapter SHALL be `payment-provider`. A name not in the known list SHALL refuse startup naming `MOCK_DATA`. A non-empty `MOCK_DATA` with a strict ENV SHALL be refused by `config.Load()` before any other group is validated, and the error SHALL name `MOCK_DATA`. When `payment-provider` is active the service SHALL log once at boot that fixture data is served. With the adapter active, `ProcessMockPayment` SHALL run the same ownership checks, order lookup, status compare-and-set and same-transaction `PaymentSettled` outbox write as the real path; only the provider outcome SHALL come from the fixture. `MOCK_PAYMENTS` SHALL NOT be read.

#### Scenario: The fixture provider settles through the real path
- **WHEN** `MOCK_DATA=payment-provider` and the buyer of a PENDING order calls `ProcessMockPayment` with `simulate_success=true`
- **THEN** the transaction in Postgres reads PAID with `provider_reference` `mock-<transaction id>` and exactly 1 `payment_outbox_events` row of type `platform.payment.v1.PaymentSettled` exists for the order
- **VERIFIED BY**: `payment` `internal/rpc` `TestMockDataProviderSettlesThroughRealPath`

#### Scenario: A simulated failure sets FAILED and writes no outbox row
- **WHEN** `MOCK_DATA=payment-provider` and the buyer calls `ProcessMockPayment` with `simulate_success=false`
- **THEN** the transaction reads FAILED and 0 outbox rows exist for the order
- **VERIFIED BY**: `payment` `internal/payment` `TestMockDataProviderFailureWritesNoOutbox`

#### Scenario: Without the adapter the mock RPC is refused
- **WHEN** `MOCK_DATA` is empty and any caller calls `ProcessMockPayment`
- **THEN** the call fails with `failed_precondition` "mock payments are disabled" and the transaction is unchanged
- **VERIFIED BY**: `payment` `internal/rpc` `TestProcessMockPayment_DisabledByDefault`

#### Scenario: MOCK_PAYMENTS no longer enables anything
- **WHEN** the service starts with `MOCK_PAYMENTS=true` and `MOCK_DATA` empty
- **THEN** `ProcessMockPayment` fails with `failed_precondition`
- **VERIFIED BY**: `payment` `internal/app` `TestMockPaymentRefusedWithoutMockData`

#### Scenario: A strict environment refuses mock data before validating anything else
- **WHEN** `config.Load()` runs with `ENV=production`, `MOCK_DATA=payment-provider` and `DATABASE_URL` empty
- **THEN** the returned error names `MOCK_DATA`
- **VERIFIED BY**: `payment` `internal/config` `TestMockDataRefusedBeforeValidation`

#### Scenario: An unknown adapter refuses startup
- **WHEN** the service starts with `ENV=local` and `MOCK_DATA=payment-provider,llm`
- **THEN** startup fails with an error naming `MOCK_DATA` and the known adapter `payment-provider`
- **VERIFIED BY**: `payment` `internal/app` `TestRunRefusesUnknownMockAdapter`

#### Scenario: Active mock data is logged once
- **WHEN** the service starts with `MOCK_DATA=payment-provider`
- **THEN** the boot log holds exactly 1 warning naming adapter `payment-provider`
- **VERIFIED BY**: `payment` `internal/app` `TestActiveMockDataIsLoggedOnce`

#### Scenario: A user who is neither the buyer nor an admin cannot use the mock path
- **WHEN** `MOCK_DATA=payment-provider` and another buyer, or a member of the staff, calls `ProcessMockPayment` for a transaction they do not own
- **THEN** the call fails with `permission_denied` and the transaction is unchanged
- **VERIFIED BY**: `payment` `internal/rpc` `TestProcessMockPayment_Errors`

### Requirement: Every dependency is always on and has no runtime fallback

`app.Run` SHALL open Postgres with `postgres.Open`, create the Kafka producer, dial the order and audit upstreams, start the outbox relayer, the outbox purge and the settlement consumer in every ENV. Startup SHALL fail with a non-zero exit when Postgres is unreachable. `payment.NewService` SHALL require a transaction writer, a ledger repository and a settlement ledger and SHALL return an error for a nil one. In-memory stores SHALL exist only in `internal/store/fake`, and neither `cmd/server` nor `internal/app` SHALL import that package. A settle SHALL always write the payment status and the outbox row in one transaction.

#### Scenario: An unreachable database fails startup
- **WHEN** `app.Run` starts with `ENV=local` and a `DATABASE_URL` that refuses connections
- **THEN** it returns an error that wraps the database open failure and no gRPC listener is opened
- **VERIFIED BY**: `payment` `internal/app` `TestRunFailsWhenDatabaseUnreachable`

#### Scenario: The service refuses a missing transaction writer
- **WHEN** `payment.NewService` is built with a nil transaction writer
- **THEN** it returns an error naming the transaction writer
- **VERIFIED BY**: `payment` `internal/payment` `TestNewServiceRequiresTxWriter`

#### Scenario: Production wiring imports no in-memory store
- **WHEN** the import graph of `cmd/server` and `internal/app` is listed
- **THEN** it contains no package under `internal/store/fake`
- **VERIFIED BY**: `payment` `internal/app` `TestProductionWiringImportsNoInMemoryStore`

#### Scenario: Settle writes the payment and its outbox row in one transaction
- **WHEN** a PENDING payment is settled and the outbox insert fails
- **THEN** the transaction rolls back, the payment still reads PENDING and 0 outbox rows exist; with a working insert the payment reads PAID with 1 outbox row
- **VERIFIED BY**: `payment` `internal/payment` `TestService_Settle_WritesPaymentAndOutboxAtomically`

### Requirement: Health separates readiness from liveness

The gRPC health service SHALL report the overall status `""` from the registered check `postgres` only: Kafka is not a readiness check, and the service SHALL stay ready while the broker is down (the outbox retries and the consumer reconnects). A broker that stops at any moment SHALL NOT end the service. The service SHALL report the service `liveness` as SERVING for as long as the process runs, independent of those checks. On shutdown the overall status SHALL turn NOT_SERVING before the server stops.

#### Scenario: A database outage makes the service not ready but alive
- **WHEN** the Postgres check fails for one probe interval
- **THEN** the overall health status is NOT_SERVING and the `liveness` service is SERVING
- **VERIFIED BY**: `payment` `internal/app` `TestReadinessFollowsPostgresLivenessDoesNot`

#### Scenario: A broker outage does not make the service not ready
- **WHEN** the Kafka broker is unreachable while Postgres is healthy
- **THEN** the overall health status stays SERVING and the `liveness` service is SERVING
- **VERIFIED BY**: `payment` `internal/app` `TestReadinessIgnoresKafka`

#### Scenario: Recovery restores readiness
- **WHEN** the Postgres check passes again
- **THEN** the overall health status returns to SERVING within one probe interval
- **VERIFIED BY**: `payment` `internal/app` `TestRecoveryRestoresReadiness`

#### Scenario: Shutdown drains health first
- **WHEN** the context passed to `app.Run` is cancelled
- **THEN** the overall status is NOT_SERVING before the gRPC listener closes, and `Run` returns nil within `SHUTDOWN_GRACE`
- **VERIFIED BY**: `payment` `internal/app` `TestShutdownDrainsHealthFirst`

#### Scenario: payment outlives a broker that stops before the commit
- **WHEN** a consumer of the running service has applied an event and the broker stops before the offset is committed, for 15 s
- **THEN** `app.Run` does not return, `""` and `liveness` stay SERVING, and after the broker is back the next event is applied
- **VERIFIED BY**: `contexts/payment/payment/internal/app` `TestServiceOutlivesABrokerThatStopsBeforeTheCommit`

### Requirement: Docker-backed tests run and never skip

The Postgres and Kafka test suites of `payment` SHALL run under `GO_SDK_REQUIRE_DOCKER=1`, and a missing Docker daemon SHALL fail the suite instead of skipping it. A skipped Docker-backed test SHALL count as a gate failure.

#### Scenario: A missing Docker daemon fails the suite
- **WHEN** `go test ./internal/store/...` runs with `GO_SDK_REQUIRE_DOCKER=1` and no Docker daemon
- **THEN** the run exits non-zero and reports 0 skipped tests
- **VERIFIED BY**: `payment` `internal/store` `TestDockerRequiredFailsInsteadOfSkipping`

### Requirement: Payment events are relayed from the SDK outbox

The `PaymentSettled` event SHALL be enqueued with `outbox.Store.EnqueueTx` into `payment_outbox_events` in the settle transaction, with `event_id` equal to the envelope `event_id`, `aggregate_id` equal to the order id and the marshalled envelope as payload. The SDK `outbox.Relayer` SHALL publish it to topic `payment.events` keyed by the order id. The initial migration SHALL create `payment_outbox_events` in the SDK shape, with `seq` numbered from its own sequence. A permanent publish error SHALL park the row; a transient error SHALL retry. Published rows SHALL be purged after 7 days by `outbox.Store.Purge` called on a schedule inside the service.

#### Scenario: A settled payment is published once with its envelope
- **WHEN** a payment is settled PAID and the relayer runs
- **THEN** exactly 1 record is produced to `payment.events` with key equal to the order id and a value that unmarshals to an `EventEnvelope` of type `platform.payment.v1.PaymentSettled` whose `event_id` equals the outbox `event_id`
- **VERIFIED BY**: `payment` `internal/store` `TestSettleEventIsRelayedOnce`

#### Scenario: Published rows older than 7 days are purged
- **WHEN** the scheduled purge runs with one row published 8 days ago, one published 6 days ago and one pending row created 9 days ago
- **THEN** only the row published 8 days ago is deleted
- **VERIFIED BY**: `payment` `internal/store` `TestPurgeDeletesPublishedRowsOlderThanSevenDays`

#### Scenario: The purge runs on a schedule inside the service
- **WHEN** `app.Run` has been up for more than one purge interval with a published row older than 7 days
- **THEN** that row is gone and the pending rows are untouched
- **VERIFIED BY**: `payment` `internal/app` `TestPurgeRunsInsideTheService`

#### Scenario: Events of one order stay ordered after a retry
- **WHEN** the first of two events of one order fails to publish once and then succeeds
- **THEN** the second event is not published before the first
- **VERIFIED BY**: `payment` `internal/store` `TestClaimPendingKeepsCreationOrder_Postgres`

#### Scenario: A broker outage delays but never loses the event
- **WHEN** the publisher returns a transient error for the first 2 attempts of a pending row
- **THEN** the row stays `pending` with `attempts` 2 and the third attempt publishes it and marks it `published`
- **VERIFIED BY**: `payment` `internal/store` `TestRelayerRetriesTransientPublishErrors`

#### Scenario: A row that cannot be encoded is parked
- **WHEN** the publisher returns an `outbox.Permanent` error for a row
- **THEN** the row has status `failed`, is not retried, and a later row of another order is still published
- **VERIFIED BY**: `payment` `internal/store` `TestRelayerParksPermanentErrors`

#### Scenario: The outbox table has the SDK shape
- **WHEN** the initial migration has run and a second table is created with `outbox.SchemaSQL`
- **THEN** `payment_outbox_events` has the same columns, types, nullability and defaults as that table, and the same status, aggregate and pending indexes
- **VERIFIED BY**: `payment` `internal/store` `TestOutboxTableMatchesSDKSchema`

### Requirement: The settlement consumer runs on the SDK consume loop

The consumer of `order.events` SHALL use `consume.Consumer` with group `payment.settlement`, dead-letter topic `order.events.payment-settlement.dlq` and `kgo.ConsumeResetOffset(AtEnd)` for a new group. It SHALL credit the seller on `OrderPaidEvent`, settle the payment of an order that needs none on `OrderPlaced`, write the platform share of a cash order on `OrderCompleted`, release the money of an order on `OrderReturnsClosed`, book or refuse a decided undo on `UndoDecided` and `UndoMoneyRepeated` and read on `UndoProgressed` the end of its cash (`undo-booking`) and a ruling on it (`cash-debts`), and ignore every other type, `OrderCancelled` included. A refused undo is an answer and commits its record. A malformed record, and one that can never be applied nor answered, SHALL be wrapped with `consume.Permanent` and parked on the dead-letter topic without retries and without blocking later records. A transient error SHALL be retried with backoff for a budget of 25 seconds counted from the record's first failure (`RetryBudget` 25 s, no `MaxAttempts`) and then parked; the loop SHALL poll one record at a time (`MaxPollRecords` 1), so one poll takes at most the budget plus one handler call, under the 60 second group rebalance timeout. Logs SHALL carry the key fingerprint (`key_fp`) and never the raw record key.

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

### Requirement: The ledger list keeps its cursor format on the SDK pagination helpers

`ListLedgerEntries` SHALL clamp the page size with `pagination.Clamp(size, 20, 100)` and SHALL keep its existing offset cursor format (base64 of `o:<offset>`) with the service's own codec, because SDK v1.0.2 `pagination.EncodeOffset` emits a different format. A cursor produced before this change SHALL decode to the same offset. A malformed cursor SHALL fail with `InvalidArgument`.

#### Scenario: A cursor from the previous build still pages
- **WHEN** a cursor string produced by the pre-migration encoder for offset 20 is passed to `ListLedgerEntries`
- **THEN** the page starts at the 21st newest entry
- **VERIFIED BY**: `payment` `internal/rpc` `TestLedgerCursorFormatIsUnchanged`

#### Scenario: The page size is clamped
- **WHEN** `ListLedgerEntries` is called with page size 0 and again with 500
- **THEN** the pages hold at most 20 and at most 100 entries respectively
- **VERIFIED BY**: `payment` `internal/rpc` `TestLedgerPageSizeClamped`

#### Scenario: A malformed cursor is rejected
- **WHEN** `ListLedgerEntries` is called with cursor `not-a-cursor`
- **THEN** the call fails with `invalid_argument`
- **VERIFIED BY**: `payment` `internal/rpc` `TestLedgerMalformedCursorInvalidArgument`

#### Scenario: A seller cannot page another seller's ledger
- **WHEN** a user principal calls `ListLedgerEntries` with another seller's id
- **THEN** the call fails with `permission_denied`
- **VERIFIED BY**: `payment` `internal/rpc` `TestWalletRPCAccess`

### Requirement: payment is a unit of the root module with the ADR-0016 layout

`contexts/payment/payment` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). The root `Makefile` SHALL run its gate with `UNIT=contexts/payment/payment` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. The binary SHALL be `cmd/server/main.go`, which loads settings and calls `internal/app.Run(ctx, settings)`. The packages `internal/bootstrap`, `internal/interceptor` and `internal/grpcserver` SHALL NOT exist.

#### Scenario: Shared make and lint files are referenced, not copied
- **WHEN** the files of `payment` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: `payment` `internal/app` `TestMakefileIncludesSharedGoServiceMk`

#### Scenario: Hand-rolled infrastructure packages are gone
- **WHEN** the directories under `contexts/payment/payment/internal` are listed
- **THEN** `bootstrap`, `interceptor` and `grpcserver` are absent, and `internal/app`, `internal/config`, `internal/rpc`, `internal/payment`, `internal/settlement` and `internal/store` are present
- **VERIFIED BY**: `payment` `internal/app` `TestHandRolledInfrastructurePackagesAreGone`

### Requirement: payment never migrates at boot

`app.Run` SHALL NOT apply, create or alter any schema. The migration `0001_init` of `contexts/payment/migrations/payment` SHALL be reversible.

#### Scenario: Booting the service never migrates
- **WHEN** `app.Run` starts against an empty Postgres with no migration applied
- **THEN** no table of the service is created and the overall health status is NOT_SERVING
- **VERIFIED BY**: `payment` `internal/app` `TestRunDoesNotMigrate`

#### Scenario: Payout queue: The queue index is applied and reverted
- **WHEN** `0001_init` is applied up, down and up again
- **THEN** `payout_requests` has the index on `(status, created_at, id)` after each up, and no table is left after the down
- **VERIFIED BY**: `payment` `internal/store` `TestMigrationsApplyUpDownUp`

### Requirement: The payment service lists the methods it can serve

`PaymentService.ListPaymentMethods` SHALL return cash on delivery first, followed by the online methods of the active provider adapter. The live adapter SHALL name no method. The `payment-provider` fixture SHALL name `MOCK_MOMO`, `MOCK_BANK` and `MOCK_CARD`, in this order. The call SHALL need no principal and SHALL read no database and no other service.

#### Scenario: Payment methods: the fixture provider lists every mock method
- **WHEN** the service runs with `MOCK_DATA=payment-provider` and a caller without a principal calls `ListPaymentMethods`
- **THEN** the system SHALL answer `COD`, `MOCK_MOMO`, `MOCK_BANK`, `MOCK_CARD` in this order
- **VERIFIED BY**: `payment` `internal/app` `TestListPaymentMethodsFollowsTheActiveAdapter`; `payment` `internal/payment` `TestPaymentMethodsStartWithCashOnDelivery`

#### Scenario: Payment methods: without a provider only cash on delivery is listed
- **WHEN** the service runs with `MOCK_DATA` empty and a caller calls `ListPaymentMethods`
- **THEN** the system SHALL answer `COD` only
- **VERIFIED BY**: `payment` `internal/app` `TestListPaymentMethodsFollowsTheActiveAdapter`; `payment` `internal/payment` `TestPaymentMethodsStartWithCashOnDelivery`

### Requirement: A payment takes its method from the order

`CreatePayment` SHALL store the payment method that `order` reports for the order and SHALL ignore `CreatePaymentRequest.method`. When the order has no open transaction and its method is cash on delivery, is unspecified, or is not listed by the active provider adapter, `CreatePayment` SHALL fail with `FAILED_PRECONDITION` and the `ErrorInfo` reason `PAYMENT_METHOD_DISABLED`, and SHALL store nothing. The checks of the caller and of the order state SHALL come first. An existing open transaction SHALL be returned without this check.

#### Scenario: Payment methods: the order decides the method
- **WHEN** the buyer of a PENDING order with method `MOCK_MOMO` calls `CreatePayment` with method `MOCK_CARD`
- **THEN** the system SHALL store and return a transaction with method `MOCK_MOMO`
- **VERIFIED BY**: `payment` `internal/rpc` `TestCreatePaymentTakesTheMethodFromTheOrder`

#### Scenario: Payment methods: a cash-on-delivery order cannot be paid online
- **WHEN** the buyer of a PENDING order whose method is `COD`, or is unspecified, calls `CreatePayment` with method `MOCK_BANK`
- **THEN** the call fails with `failed_precondition` and reason `PAYMENT_METHOD_DISABLED`, and 0 transactions exist for the order
- **VERIFIED BY**: `payment` `internal/rpc` `TestCreatePaymentRefusesAMethodThatIsNotServed`

#### Scenario: Payment methods: a method without a provider is refused
- **WHEN** `MOCK_DATA` is empty and the buyer of a PENDING order with method `MOCK_CARD` calls `CreatePayment`
- **THEN** the call fails with `failed_precondition` and reason `PAYMENT_METHOD_DISABLED`, and 0 transactions exist for the order
- **VERIFIED BY**: `payment` `internal/rpc` `TestCreatePaymentRefusesAMethodThatIsNotServed`

#### Scenario: Payment methods: an existing transaction is still returned
- **WHEN** an order with method `MOCK_CARD` has a PENDING transaction, `MOCK_DATA` is now empty and its buyer calls `CreatePayment`
- **THEN** the system SHALL return the existing transaction and store no second one
- **VERIFIED BY**: `payment` `internal/rpc` `TestCreatePaymentReturnsAnExistingTransactionOfADisabledMethod`

#### Scenario: Payment methods: a stranger does not learn the method
- **WHEN** a user who is not the buyer calls `CreatePayment` for a PENDING cash-on-delivery order
- **THEN** the call fails with `permission_denied` and carries no reason `PAYMENT_METHOD_DISABLED`
- **VERIFIED BY**: `payment` `internal/rpc` `TestCreatePaymentRefusesAStrangerBeforeTheMethod`

### Requirement: One attempt pays one or more orders of a checkout

`StartPayment` SHALL take 1 to 20 order ids. Every order SHALL belong to the caller, be PENDING and be before its payment deadline; all orders SHALL have the same online method, which the active adapter serves, and the same non-empty `checkout_id` (one order alone needs none). The method SHALL be read from the orders. The amount SHALL be the sum of the order totals and the attempt SHALL end at the earlier of 15 minutes and the first payment deadline. The same set of orders SHALL return its open attempt. Another set that shares an order SHALL mark the old attempt SUPERSEDED. A refused call SHALL store nothing. An order with a total of 0 SHALL be refused, because its placement settles it. The redirect address SHALL be a path of the shop or an https address on a host that the adapter names.

#### Scenario: Provider payment: two shops are paid with one attempt
- **WHEN** a buyer starts a payment for two PENDING orders of one checkout, 300000 and 120000 VND, and pays at the provider
- **THEN** there is one attempt of 420000 VND, both payments read PAID and each order has exactly one `PaymentSettled` row
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/attempt_test.go` `TestOneAttemptPaysEveryOrderOfACheckout`; `e2e/tests/e2e/features/payment/provider_payment.feature` `Provider payment: two shops are paid with one attempt`

#### Scenario: Provider payment: orders that cannot be paid together are refused
- **WHEN** a buyer starts a payment for no order, 21 orders, a foreign order, a cash-on-delivery order, orders of two methods or two checkouts, a shipped order, or an order past its deadline
- **THEN** each call fails and no payment is stored
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/attempt_test.go` `TestStartPaymentRefusesOrdersThatCannotBePaidTogether`

#### Scenario: Provider payment: a repeated start returns the open attempt
- **WHEN** a buyer starts a payment for the same two orders twice, and then for one of them
- **THEN** the second call returns the first attempt, the third opens a new attempt, and the first attempt reads SUPERSEDED
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/attempt_test.go` `TestARepeatedStartReturnsTheOpenAttemptAndAnotherSetReplacesIt`

#### Scenario: Provider payment: an attempt ends at the first payment deadline
- **WHEN** one of two orders has 4 minutes left to be paid
- **THEN** the attempt expires after 4 minutes, while an attempt for an order with more time expires after 15 minutes
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/attempt_test.go` `TestAnAttemptEndsAtTheFirstPaymentDeadline`

#### Scenario: Provider payment: an order of zero opens no payment
- **WHEN** a buyer starts a payment for an order with a total of 0, alone or with another order
- **THEN** the call fails and no payment is stored
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/attempt_test.go` `TestAFreeOrderOpensNoPayment`

#### Scenario: Provider payment: a refused payment can be tried again
- **WHEN** the provider reports a refused payment and the buyer starts the payment again
- **THEN** the first attempt reads FAILED, a new attempt opens, and paying it settles the order
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/attempt_test.go` `TestARefusedPaymentCanBeTriedAgain`

### Requirement: Received money is recorded before any order is touched

A paid result of the provider SHALL first be stored as a receipt under its provider transaction id and committed. In a second transaction every item of the attempt SHALL be decided from a fresh read of its order: PENDING settles the payment with its `PaymentSettled` row; cancelled, paid or no longer pending stores one `unmatched_money` row for the item and settles nothing. An amount other than the attempt's, a second payment of a settled attempt and an unknown attempt SHALL store the whole amount as one `unmatched_money` row. The settled and the unmatched parts of a receipt SHALL add up to its amount. When an order cannot be read, the receipt SHALL stay open and be tried again. A receipt SHALL be applied once, whatever the number of callbacks, status checks and replicas. A refused result SHALL never undo a receipt. Money for a SUPERSEDED, FAILED or EXPIRED attempt SHALL take the same path.

#### Scenario: Provider payment: a repeated callback settles once
- **WHEN** the same signed callback arrives 10 more times in parallel after the payment was settled
- **THEN** the payment reads PAID, one `PaymentSettled` row exists and there is no unmatched money
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestARepeatedCallbackSettlesOnce`; `contexts/payment/payment/internal/payment/callback_test.go` `TestARepeatedCallbackIsAnsweredWith200AndLeavesBothOrdersPaid`

#### Scenario: Provider payment: the callback and the status check race
- **WHEN** 10 callbacks and 10 status checks of two replicas report the same payment at the same time
- **THEN** each order of the attempt is settled once and there is no unmatched money
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestParallelFirstCallbacksAndTheStatusCheckSettleOnce`

#### Scenario: Provider payment: a wrong amount settles nothing
- **WHEN** the provider reports 1001 VND for an attempt of 1000 VND
- **THEN** the payment stays PENDING, 1001 VND are kept as WRONG_AMOUNT, and a later payment of the right amount settles the order
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestAWrongAmountSettlesNothing`

#### Scenario: Provider payment: a second real payment is kept as unmatched money
- **WHEN** a buyer pays the same attempt twice at the provider
- **THEN** the orders are settled once and the whole second amount is kept as DUPLICATE_PAYMENT
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestASecondPaymentOfOneAttemptIsKeptAsUnmatchedMoney`

#### Scenario: Provider payment: a cancelled order leaves its part of the money unmatched
- **WHEN** one of two orders is cancelled while the payment is open and the buyer pays both
- **THEN** the other order is PAID and one ORDER_CANCELLED row holds the amount of the cancelled one
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestMoneyForACancelledOrderIsKeptApartFromTheOtherOrder`; `e2e/tests/e2e/features/payment/provider_payment.feature` `Provider payment: a cancelled order does not stop the other one`

#### Scenario: Provider payment: money waits while the order service is down
- **WHEN** a paid callback arrives while `order` is unreachable
- **THEN** the provider gets 200, the attempt reads as being confirmed, a new start offers no page to pay again, and the sweep settles the order once `order` answers
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestMoneyWaitsWhileTheOrderServiceIsDown`

#### Scenario: Provider payment: late money still pays an open order
- **WHEN** money arrives for an EXPIRED attempt, or for a SUPERSEDED attempt whose successor is paid too
- **THEN** the open order is settled once and the second amount for it is kept as ALREADY_PAID
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestLateMoneyStillPaysAnOpenOrder`

#### Scenario: Provider payment: a refusal after the money changes nothing
- **WHEN** a refused result arrives after a paid one whose order could not be read yet
- **THEN** the payment is not marked FAILED and the sweep settles it
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestARefusalAfterTheMoneyChangesNothing`

### Requirement: A lost callback is found by asking the provider

A sweep SHALL ask the provider about every open attempt after `PAYMENT_CHECK_AFTER` and at that interval until 15 minutes after the attempt expired, and SHALL then ask one last time and close it. A STARTED attempt SHALL be closed as EXPIRED. Rows SHALL be claimed with `SKIP LOCKED`. A failed question SHALL NOT close the attempt and SHALL NOT stop the check of other attempts.

#### Scenario: Provider payment: a lost callback is found by the status check
- **WHEN** a buyer pays and the provider sends no callback
- **THEN** the payment is PENDING after 4 minutes and PAID after the check that follows 5 minutes
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestALostCallbackIsFoundByTheStatusCheck`; `contexts/payment/payment/internal/app/status_check_test.go` `TestTheRunningServiceFindsALostCallbackByItsStatusCheck`

#### Scenario: Provider payment: a failed status check stops nothing else
- **WHEN** the provider fails to answer for one attempt that has expired and answers for another
- **THEN** the other attempt is settled in the same sweep, the first stays open, and it is closed as EXPIRED once the provider answers
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestAFailedStatusCheckStopsNothingElse`

### Requirement: Every provider adapter keeps one contract

An adapter SHALL start the same attempt twice with the same result, SHALL refuse a callback without a valid signature, and SHALL answer 200 only for a stored payment. Without an adapter every call SHALL be refused. The mock adapter SHALL sign every field of its callback with HMAC-SHA256 under `MOCK_PROVIDER_SECRET`. The service SHALL refuse to start when `MOCK_DATA` names `payment-provider` and the secret has fewer than 16 characters.

#### Scenario: Provider payment: every adapter keeps the port
- **WHEN** the contract suite runs against each adapter and against a service without one
- **THEN** every adapter passes it, and without an adapter start, callback and status check are refused
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_contract_test.go` `TestEveryProviderKeepsThePort`

#### Scenario: Provider payment: a forged callback changes nothing
- **WHEN** a callback arrives without a signature, with another one, or with a changed outcome, attempt, amount or extra field
- **THEN** each is answered with HTTP 400 and no attempt and no payment changes
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/callback_test.go` `TestAForgedCallbackChangesNothing`; `edge/gateway/internal/edge/payment_callback_test.go` `TestAProviderCallbackReachesPaymentAsItCame`

#### Scenario: Provider payment: the mock provider needs a secret
- **WHEN** `MOCK_DATA` names `payment-provider` and `MOCK_PROVIDER_SECRET` has 5 characters
- **THEN** the provider is refused with an error that names `MOCK_PROVIDER_SECRET`
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/attempt_test.go` `TestTheProviderNeedsASecretOnlyWithMockData`

### Requirement: Settings refuse unsafe values and have no dependency flags

`config.Load()` SHALL bind Settings with `sdkconfig.Load`. `ENV` SHALL be required with no default. The declared env keys SHALL NOT include `DATABASE_ENABLED`, `KAFKA_ENABLED`, `PAYMENT_SETTLEMENT_CONSUMER_ENABLED`, `MOCK_PAYMENTS`, `SHUTDOWN_GRACE_SECONDS` or `UPSTREAM_CALL_TIMEOUT_SECONDS`. `DATABASE_URL`, `UPSTREAM_ORDER_ADDR` and `UPSTREAM_AUDIT_ADDR` SHALL be required in every ENV: an upstream the service uses has no fallback mode. `GRPC_REFLECTION_ENABLED` SHALL default to false and SHALL be refused when ENV is not `local` or `test`. When ENV is a strict environment (staging, stage, prod, production) `KAFKA_BROKERS` and `LOG_KEY_FP_SECRET` SHALL be required; in a local ENV they SHALL default to `localhost:9092` and the documented local secret. `.env.example` SHALL document every declared key. `PAYOUT_HOLD_DAYS` and `PAYOUT_HOLD_WINDOW` SHALL NOT be declared.

#### Scenario: A missing ENV refuses to start
- **WHEN** `config.Load()` runs with `ENV` unset and every other required key set
- **THEN** it returns an error that names `ENV`
- **VERIFIED BY**: `payment` `internal/config` `TestLoadRefusesMissingEnv`

#### Scenario: An empty database URL refuses to start in every environment
- **WHEN** `config.Load()` runs with `ENV=local` and `DATABASE_URL` empty
- **THEN** it returns an error that names `DATABASE_URL`
- **VERIFIED BY**: `payment` `internal/config` `TestLoadRefusesEmptyDatabaseURL`

#### Scenario: Removed keys are not declared
- **WHEN** the env keys declared by `Settings` are listed
- **THEN** none of `DATABASE_ENABLED`, `KAFKA_ENABLED`, `PAYMENT_SETTLEMENT_CONSUMER_ENABLED`, `MOCK_PAYMENTS`, `SHUTDOWN_GRACE_SECONDS`, `UPSTREAM_CALL_TIMEOUT_SECONDS` is in the list, and `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED` are
- **VERIFIED BY**: `payment` `internal/config` `TestRemovedKeysAreNotDeclared`

#### Scenario: Reflection is off by default
- **WHEN** `config.Load()` runs with `ENV=local` and `GRPC_REFLECTION_ENABLED` unset
- **THEN** `Settings.ReflectionEnabled` is false and the started server answers a reflection request with `Unimplemented`
- **VERIFIED BY**: `payment` `internal/app` `TestReflectionOffByDefault`

#### Scenario: Reflection is refused in a strict environment
- **WHEN** `config.Load()` runs with `ENV=production` and `GRPC_REFLECTION_ENABLED=true`
- **THEN** it returns an error that names `GRPC_REFLECTION_ENABLED`
- **VERIFIED BY**: `payment` `internal/config` `TestReflectionRefusedInStrictEnv`

#### Scenario: A strict environment requires brokers, upstream addresses and key secret
- **WHEN** `config.Load()` runs with `ENV=staging`, `DATABASE_URL` set, and `KAFKA_BROKERS`, `UPSTREAM_ORDER_ADDR`, `UPSTREAM_AUDIT_ADDR` and `LOG_KEY_FP_SECRET` unset
- **THEN** it returns one error naming all four keys
- **VERIFIED BY**: `payment` `internal/config` `TestStrictEnvRequiresBrokersAuditAndKeySecret`

#### Scenario: Upstream addresses are required in every environment
- **WHEN** `config.Load()` runs with `ENV=local`, `DATABASE_URL` set, and `UPSTREAM_ORDER_ADDR` and `UPSTREAM_AUDIT_ADDR` unset
- **THEN** it returns one error naming both `UPSTREAM_ORDER_ADDR` and `UPSTREAM_AUDIT_ADDR`, and with both set the same input loads with brokers `localhost:9092`
- **VERIFIED BY**: `payment` `internal/config` `TestUpstreamAddrsRequiredInEveryEnv`

#### Scenario: .env.example documents every key
- **WHEN** the keys declared by `Settings` are compared with the keys in `.env.example`
- **THEN** every declared key appears in `.env.example` and no removed key does
- **VERIFIED BY**: `payment` `internal/config` `TestEnvExampleInSync`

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

### Requirement: Every refusal of payment names its reason

Every `FAILED_PRECONDITION` and `ALREADY_EXISTS` of `payment` SHALL carry an `ErrorInfo` with the domain `payment` and a reason of `contracts/testdata/refusal-reasons.json`, and so SHALL a bank that is not supported. The reasons SHALL come from the one error table of the service. The apps SHALL show a text of their own for every reason that they can meet. A caller who is not the buyer SHALL be refused before any of these reasons.

#### Scenario: Payment reasons: Each refused payment says why

- **WHEN** a buyer starts a payment after its deadline, for a cancelled, a refunded and a paid order, and for orders of two checkouts
- **THEN** the calls fail with `PAYMENT_DEADLINE_PASSED`, `ORDER_NOT_AWAITING_PAYMENT` three times and `CHECKOUT_MIXED`, and no attempt exists
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/refusal_reasons_test.go` `TestEachRefusedPaymentSaysWhy`

#### Scenario: Payment reasons: No rule is without one

- **WHEN** the test walks the error table of the service and the source test looks for a bare refusal
- **THEN** each rule with one of the two codes has a reason of the shared table, and a new one without it fails the test
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/refusal_reasons_test.go` `TestNoRefusalIsWithoutAReason`, `contracts/refusal_reasons_contract_test.go` `TestEveryEmittedRefusalReasonIsInTheTableTheAppsRead`

#### Scenario: Payment reasons: Another person learns nothing

- **WHEN** another buyer starts a payment for a cancelled order and for one that waits for its payment
- **THEN** both fail with `PERMISSION_DENIED` and without a reason
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/refusal_reasons_test.go` `TestAnotherPersonLearnsNothing`

#### Scenario: Payment reasons: The apps have a text for each

- **WHEN** each reason of `payment` is given to the app that the table names as its audience
- **THEN** buyer, seller and staff read a text of its own and not the generic one, and an unknown reason reads as the generic one
- **VERIFIED BY**: `apps/buyer/src/features/order/refusals.contract.test.ts` `every payment refusal has its text`, `apps/seller/src/features/seller/actions.test.ts` `names each refused payout`, `apps/admin/src/features/admin/refusals.contract.test.ts` `payment/PAYOUT_NOT_BOOKED`

### Requirement: Payment answers with codes and not with sentences

`ProviderRefund.last_error` SHALL say why the last try failed as one of no answer, no provider and refused. The code that a provider sent SHALL stay in the database and the log of `payment` and SHALL NOT be in a response. No response of `payment` SHALL hold a sentence for a person.

#### Scenario: Payment codes: The word of the provider stays inside

- **WHEN** a provider refuses a transfer with the code `ACC-0123456789 NGUYEN VAN A`, another does not answer, and a third is not configured
- **THEN** `ListProviderRefunds` answers REFUSED, NO_ANSWER and NO_PROVIDER, and no response has any part of the first code
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/provider_refund_test.go` `TestTheWordOfTheProviderStaysInside`

#### Scenario: Payment codes: A mock payment answers without a sentence

- **WHEN** a mock payment succeeds, fails and is repeated
- **THEN** the response has the transaction and whether it succeeded, and its message is empty
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/mock_payment_test.go` `TestAMockPaymentAnswersWithoutASentence`

### Requirement: The transfers of one order can be listed

`ListProviderRefunds` with an order id SHALL answer only the transfers of this order (those of its undos and those of money that paid it too late or twice), in every state unless one is named, with the same permission `refund.view`. An order without a transfer SHALL give an empty list.

#### Scenario: Payment codes: A stuck refund leads to its transfer

- **WHEN** an order has a stuck refund, late money and a second payment on their way, another order has one, and a transfer fits no order, and staff list the first order
- **THEN** exactly its three transfers are answered, an unknown order gives none, and a caller without `refund.view` gets `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/provider_refund_test.go` `TestAStuckRefundLeadsToItsTransfer`

### Requirement: The status of a payment does not say that money arrived

The web contract SHALL write PARTIALLY_REFUNDED as "Đã chấp nhận hoàn một phần" and REFUNDED as "Đã chấp nhận hoàn toàn bộ", because `payment` sets them when it books a refund. The payment page of staff SHALL call the sums of booked refunds "Đã ghi hoàn" and SHALL take the reason of a refund from its source.

#### Scenario: Payment codes: A booked refund is not called refunded

- **WHEN** a payment with a booked refund whose transfer failed is shown to staff
- **THEN** the page reads "Đã chấp nhận hoàn một phần" and "Đã ghi hoàn", and does not read "Đã hoàn tiền"
- **VERIFIED BY**: `packages/web/contract/src/views/payment.test.ts` `a booked refund is not called refunded`, `apps/admin/src/features/finance/PaymentView.test.tsx` `calls a booked refund booked`

### Requirement: The words of payment are gone from its contract

`PaymentRefund.reason`, `ProviderRefund.last_error_code` and `ProcessMockPaymentResponse.message` SHALL be gone, their numbers and names reserved, and no reader of the contract SHALL use them. `payment` MAY keep the raw code of the provider in its own table.

#### Scenario: Older feedback: Payment has no free word left

- **WHEN** the descriptor test reads the three messages and searches the apps, the services and the e2e suite for the accessors and JSON names that no other message has
- **THEN** the fields do not exist, their numbers are reserved, and a file that still names one fails the test
- **VERIFIED BY**: `contracts/platform/payment/v1/plain_answers_contract_test.go` `TestTheOlderWordsAreGone`
