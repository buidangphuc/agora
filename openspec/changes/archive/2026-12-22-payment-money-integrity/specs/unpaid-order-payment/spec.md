## MODIFIED Requirements

### Requirement: A cancelled payment cannot be settled

`ProcessMockPayment` SHALL refuse a CANCELLED transaction, for both success and failure simulation, with `FAILED_PRECONDITION`, leaving the status CANCELLED, and SHALL keep checking buyer-or-admin first. Before a success settle it SHALL re-read the order from team-order (`GetOrder`): a CANCELLED order refuses the settle with `FAILED_PRECONDITION` "payment cancelled" and voids the PENDING or FAILED transaction to CANCELLED, and an unreachable team-order refuses with `UNAVAILABLE` without settling. The settle SHALL proceed only when the re-read order is PENDING; any other status (PAID, SHIPPED, COMPLETED, RETURNED, or any status other than PENDING and CANCELLED) refuses with `FAILED_PRECONDITION` `order is not awaiting payment`, writes no `PaymentSettled` outbox row and leaves the transaction exactly as it was (the stray transaction is not voided). This precondition applies to every settle path that reaches the settle step (mock and any real-provider path), not only `ProcessMockPayment`.

#### Scenario: Paying a cancelled transaction is refused
- **WHEN** the buyer calls ProcessMockPayment with simulate_success=true on a CANCELLED transaction
- **THEN** the call returns `FAILED_PRECONDITION` "payment cancelled", the transaction still reads CANCELLED and no `PaymentSettled` outbox row is written
- **VERIFIED BY**: team-payment `internal/handler` `TestProcessMockPaymentCancelledRefused`

#### Scenario: Simulated failure on a cancelled transaction is refused
- **WHEN** the buyer calls ProcessMockPayment with simulate_success=false on a CANCELLED transaction
- **THEN** the call returns `FAILED_PRECONDITION` and the transaction still reads CANCELLED (not FAILED)
- **VERIFIED BY**: team-payment `internal/handler` `TestProcessMockPaymentCancelledFailureRefused`

#### Scenario: Non-owner is denied before the cancelled check
- **WHEN** a user who is neither the buyer nor an admin calls ProcessMockPayment on a CANCELLED transaction
- **THEN** the call returns `PERMISSION_DENIED`, not `FAILED_PRECONDITION`
- **VERIFIED BY**: team-payment `internal/handler` `TestProcessMockPaymentCancelledNonOwnerDenied`

#### Scenario: Settle that loses the race to the void is refused
- **WHEN** a success settle's compare-and-set finds the transaction CANCELLED because the void committed between its read and its write
- **THEN** the call returns `FAILED_PRECONDITION` "payment cancelled" and no `PaymentSettled` outbox row is written
- **VERIFIED BY**: team-payment `internal/service` `TestSettleLosingToVoidIsRefused`

#### Scenario: Settle on an order already cancelled upstream is refused and voided
- **WHEN** the buyer calls ProcessMockPayment with simulate_success=true on PENDING transaction "P-4" whose order team-order GetOrder reports CANCELLED (the transaction was opened after the cancel event was consumed)
- **THEN** the call returns `FAILED_PRECONDITION` "payment cancelled", "P-4" reads `PAYMENT_STATUS_CANCELLED` and no `PaymentSettled` outbox row is written
- **VERIFIED BY**: team-payment `internal/service` `TestProcessMockPaymentRereadsCancelledOrder`

#### Scenario: Settle is not attempted when team-order is unreachable
- **WHEN** the buyer calls ProcessMockPayment with simulate_success=true on a PENDING transaction and team-order GetOrder returns `UNAVAILABLE`
- **THEN** the call returns `UNAVAILABLE`, the transaction still reads PENDING and no `PaymentSettled` outbox row is written
- **VERIFIED BY**: team-payment `internal/handler` `TestProcessMockPaymentOrderUnavailableNoSettle`

#### Scenario: Retry payment still works before the cancel
- **WHEN** a buyer's FAILED transaction on a PENDING order is re-settled with simulate_success=true before any cancel
- **THEN** the transaction reads PAID and one `PaymentSettled` outbox row is written
- **VERIFIED BY**: team-payment `internal/service` `TestFailedTransactionCanBeResettledBeforeCancel`

#### Scenario: Cancelled order cannot open a new transaction
- **WHEN** the buyer calls CreatePayment for a CANCELLED order that has no transaction
- **THEN** the call returns `FAILED_PRECONDITION` and no transaction row exists
- **VERIFIED BY**: team-payment `internal/handler` `TestCreatePaymentCancelledOrderRefused`

#### Scenario: Settle on an order that is no longer pending is refused and leaves the transaction
- **WHEN** the buyer calls ProcessMockPayment with simulate_success=true on PENDING transaction "P-7" whose order team-order GetOrder reports SHIPPED
- **THEN** the call returns `FAILED_PRECONDITION` `order is not awaiting payment`, "P-7" still reads `PAYMENT_STATUS_PENDING` and no `PaymentSettled` outbox row is written
- **VERIFIED BY**: team-payment `internal/payment` `TestProcessMockPaymentRefusesNonPendingOrder`

#### Scenario: Settle on an already paid order's stray transaction is refused
- **WHEN** the buyer calls ProcessMockPayment with simulate_success=true on a FAILED transaction whose order GetOrder reports PAID (the order was paid through another transaction)
- **THEN** the call returns `FAILED_PRECONDITION`, the transaction still reads `PAYMENT_STATUS_FAILED` and no `PaymentSettled` outbox row is written
- **VERIFIED BY**: team-payment `internal/payment` `TestProcessMockPaymentRefusesStrayTransactionOfPaidOrder`

#### Scenario: A pending order still settles
- **WHEN** the buyer calls ProcessMockPayment with simulate_success=true on a PENDING transaction whose order GetOrder reports PENDING
- **THEN** the transaction reads PAID and exactly one `PaymentSettled` outbox row is written
- **VERIFIED BY**: team-payment `internal/payment` `TestProcessMockPaymentSettlesPendingOrder`

## ADDED Requirements

### Requirement: An order has at most one open payment transaction

The payment store SHALL refuse a second payment transaction for an order while another transaction of that order has a status other than CANCELLED (a partial unique index on `order_id` where the status is not CANCELLED). `CreatePayment` SHALL insert with `ON CONFLICT DO NOTHING` and then re-read the order's open transaction: a conflict returns the existing transaction with the same payment URL and creates nothing. Only `ErrTransactionNotFound` from the lookup SHALL mean "no transaction yet"; any other lookup error SHALL be returned to the caller as an error and SHALL NOT lead to an insert. A CANCELLED transaction SHALL NOT block a new one. The caller authorisation (the order's buyer, order PENDING) SHALL stay in front of all of this.

#### Scenario: Concurrent CreatePayment calls leave one transaction
- **WHEN** the buyer of PENDING order "O-10" sends eight concurrent CreatePayment calls
- **THEN** every call succeeds with the same payment id and exactly one transaction row exists for "O-10"
- **VERIFIED BY**: team-payment `internal/payment` `TestCreatePaymentConcurrentCallsLeaveOneTransaction` (Postgres integration)

#### Scenario: A repeated CreatePayment returns the existing transaction
- **WHEN** the buyer calls CreatePayment twice for the same PENDING order
- **THEN** both calls return the same payment id and URL `/checkout/pay/<order_id>` and the store holds 1 transaction
- **VERIFIED BY**: team-payment `internal/payment` `TestService_CreatePayment`

#### Scenario: A lookup failure is returned and nothing is inserted
- **WHEN** the lookup of the order's transaction fails with a database error other than `ErrTransactionNotFound`
- **THEN** CreatePayment returns that error (not `FAILED_PRECONDITION`, not a created transaction) and the store holds 0 new rows
- **VERIFIED BY**: team-payment `internal/payment` `TestCreatePaymentLookupErrorIsReturnedAndInsertsNothing`

#### Scenario: The store refuses a second open transaction for one order
- **WHEN** a second transaction row with status PENDING, PAID, FAILED, PARTIALLY_REFUNDED or REFUNDED is inserted directly for an order that already has one of those
- **THEN** the insert fails with SQLSTATE 23505
- **VERIFIED BY**: team-payment `internal/store` `TestMigration0020_StoreRefusesSecondOpenTransactionForOneOrder`

#### Scenario: A cancelled transaction does not block a new one
- **WHEN** an order's only transaction is CANCELLED and a new PENDING transaction is inserted for it
- **THEN** the insert succeeds
- **VERIFIED BY**: team-payment `internal/store` `TestMigration0020_CancelledTransactionDoesNotBlockANewOne`

#### Scenario: A user who is not the order's buyer cannot open a transaction
- **WHEN** a user other than the order's buyer calls CreatePayment for a PENDING order
- **THEN** the call fails with `PERMISSION_DENIED` and the store holds 0 rows for the order
- **VERIFIED BY**: team-payment `internal/payment` `TestCreatePaymentNotOrderBuyerDeniedWritesNothing`

#### Scenario: The unique index migration is its own concurrent single-statement file
- **WHEN** migrations 0001..0020 are applied to a database holding orders with at most one non-cancelled transaction, rolled back and applied again
- **THEN** each run succeeds and the index `payment_transactions_open_order_uidx` exists after the apply
- **VERIFIED BY**: team-payment `internal/store` `TestMigration0020_IndexAppliesUpDownUp`
