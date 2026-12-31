## ADDED Requirements

### Requirement: Every voucher call that an order owes is made

When an order that holds a shop or platform voucher reaches `Paid`, reaches `Completed` as cash-on-delivery, or reaches `Cancelled`, the same transaction as the status change SHALL record on the order that its voucher holds are not yet settled and whether a commit or a release is owed (column `orders.voucher_settle_state`: 0 none, 1 commit owed, 2 release owed, written by the same SQL statement as the status change in `UpdateOrderStatusFrom`, the only status write, which the consumer, cancel, expiry, auto-complete and confirm paths all use). The order service SHALL still attempt the call inline (`CommitReservation` for `<order id>` and `platform:<checkout id>`, or `ReleaseReservation` under the platform-release rule) right after the change. The lifecycle sweep SHALL retry every order whose state is not 0, at most 100 per tick, until the call succeeds, then clear the state with a compare-and-set that does not clear a state changed meanwhile. A refused call (hold already released, expired or unknown) SHALL be treated as settled and logged. A failed inline call SHALL NOT fail or undo the status change. An order that is cancelled SHALL owe a release, also when its commit was still owed or done. When `promotion` does not answer, the pass of the sweep SHALL stop. The `PaymentSettled` consumer keeps committing inline and still returns its error for redelivery.

#### Scenario: Fulfilment: A failed inline commit of a completed COD order is settled by the sweep
- **WHEN** `CommitReservation` fails with a transport error while the buyer confirms a COD order with a shop voucher, and the next lifecycle sweep runs with promotion healthy
- **THEN** the order was `Completed` at once, `voucher_settle_state` was 1 after the confirm, the sweep calls `CommitReservation` with the order id, and the state is 0 afterwards
- **VERIFIED BY**: `order` `internal/order` `TestSweepSettlesCODCommitAfterInlineFailure`

#### Scenario: Fulfilment: A failed inline commit of a paid online order is settled by the sweep
- **WHEN** the `PaymentSettled` consumer marks an order `Paid` and `CommitReservation` fails, and the sweep runs with promotion healthy
- **THEN** the sweep commits the hold and clears the state
- **VERIFIED BY**: `order` `internal/order` `TestSweepSettlesOnlinePaidCommitAfterInlineFailure`

#### Scenario: Fulfilment: A failed inline release of a cancelled order is settled by the sweep
- **WHEN** `ReleaseReservation` fails while the buyer cancels an unpaid order, and the sweep runs with promotion healthy
- **THEN** the sweep calls `ReleaseReservation` with the order id and the state is 0 afterwards; an expired unpaid order is settled the same way
- **VERIFIED BY**: `order` `internal/order` `TestSweepSettlesCancelReleaseAfterInlineFailure`

#### Scenario: Fulfilment: The sweep keeps retrying while promotion is down
- **WHEN** promotion keeps failing across three sweep ticks
- **THEN** the state stays non-zero each tick, no tick fails or panics, and the first tick with promotion healthy settles it
- **VERIFIED BY**: `order` `internal/order` `TestSweepRetriesVoucherSettlementUntilSuccess`

#### Scenario: Fulfilment: A refused settlement call is treated as settled
- **WHEN** the sweep calls `CommitReservation` for a hold that was released, or `ReleaseReservation` for an unknown hold, and promotion refuses
- **THEN** the state is cleared and a warning is logged naming the order id
- **VERIFIED BY**: `order` `internal/order` `TestSweepTreatsRefusedCommitAsSettled`

#### Scenario: Fulfilment: An order without a voucher is never marked
- **WHEN** an order with no `voucher_code` and no `platform_voucher_code` is paid, completed or cancelled
- **THEN** its `voucher_settle_state` stays 0 and the sweep makes no promotion call for it
- **VERIFIED BY**: `order` `internal/store` `TestVoucherSettleMarkIgnoresOrdersWithoutVoucher_Postgres`

#### Scenario: Fulfilment: A paid order that is later cancelled owes a release
- **WHEN** a paid online order is cancelled, once while its commit is still owed and once after it
- **THEN** `voucher_settle_state` is 2 in both cases, and a sweep that still holds the owed commit does not clear it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/voucher_settle_pg_test.go` `TestAPaidOrderThatIsCancelledOwesARelease`

#### Scenario: Fulfilment: The pass stops while promotion is down
- **WHEN** 150 orders owe a voucher call and `promotion` does not answer
- **THEN** the pass ends after the first call, and the next tick continues after the failed row
- **VERIFIED BY**: `contexts/ordering/order/internal/order/voucher_settle_test.go` `TestTheVoucherPassStopsWhilePromotionIsDown`

#### Scenario: Fulfilment: A hold that always times out does not stop the others
- **WHEN** three orders owe a voucher commit and the call for the oldest one always ends with `DEADLINE_EXCEEDED`
- **THEN** within a few ticks the other two are settled, and the oldest one still owes its commit
- **VERIFIED BY**: `contexts/ordering/order/internal/order/voucher_settle_test.go` `TestAHoldThatAlwaysTimesOutDoesNotStopTheOthers`

## MODIFIED Requirements

### Requirement: Cancelling claims the order first, then returns its stock and voucher hold

A cancel SHALL first move the order to `Cancelled` with the compare-and-set write; only the caller that wins SHALL release
the order's own reservations by their original reservation ids and then release the voucher hold placed for the order
(`ReleaseReservation` on `<order id>`, and on `platform:<checkout id>` under the rule of the platform voucher requirement).
The unpaid-order expiry sweep SHALL use the same path. A release that fails SHALL be recorded durably and retried by the
`order` sweep until it succeeds; the sweep SHALL also release reservations still held by a `Cancelled` order (a crash
between claim and release). A voucher SHALL be released however the order was paid. A voucher release failure SHALL be logged, SHALL NOT fail the cancel, and SHALL be retried by the lifecycle sweep until it succeeds (see "Every voucher call that an order owes is made"). A cancel of an order
that is not `Pending` or `Paid` SHALL fail with `FAILED_PRECONDITION` and release nothing.

#### Scenario: Cancelling a paid order restores its stock once

- **WHEN** a buyer cancels their `Paid` order for quantity 2 of a listing with stock 8
- **THEN** the order is `Cancelled` and the listing's stock is 10
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cancel_test.go` `TestCancel_PaidOrderRestoresStock`; `contexts/catalog/listing/internal/store/pg_stock_events_test.go` `TestPG_StockEvents_RealChangesOnly`

#### Scenario: Cancelling a shipped order is refused and keeps its stock

- **WHEN** a buyer cancels their `Shipped` order
- **THEN** the call fails with `failed_precondition`, the order is still `Shipped` and the listing's stock is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cancel_test.go` `TestCancel_ShippedOrderIsRefusedAndReleasesNothing`

#### Scenario: A cancel whose stock release fails is retried until the stock returns

- **WHEN** a buyer cancels a `Pending` order for quantity 2 of a listing with stock 8 while `listing` is stopped, and
  `listing` is then started again
- **THEN** the cancel succeeds with the order `Cancelled`, and within the configured reservation TTL plus two sweep
  intervals the listing's stock is 10, and stays 10
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cancel_test.go` `TestCancel_FailingReleaseIsParkedAndSwept`; `contexts/ordering/order/internal/order/cancel_test.go` `TestCancel_HangingReleaseIsBoundedAndParked`; `contexts/ordering/order/internal/order/compensation_retry_test.go` `TestCompensationReleaseParksAfterThreeFailures`; `contexts/ordering/order/internal/app/sweep_test.go` `TestReservationSweepRetriesAfterFailure`

#### Scenario: Fulfilment: Cancelling an order releases its bound voucher hold
- **WHEN** a buyer cancels a `Pending` order whose shop voucher hold was bound to it at placement
- **THEN** `ReleaseReservation` is called once with the order id and the order is `Cancelled`
- **VERIFIED BY**: `order` `internal/order` `TestCancelOrderReleasesBoundVoucherHold`

#### Scenario: Fulfilment: A failing voucher release does not fail the cancel
- **WHEN** `ReleaseReservation` fails with a transport error while the buyer cancels a `Pending` order that holds a voucher
- **THEN** the cancel succeeds with the order `Cancelled`
- **VERIFIED BY**: `order` `internal/order` `TestCancelPlatformReleaseErrorNeverFailsCancel`

#### Scenario: Fulfilment: Cancelling a paid order gives its used voucher back
- **WHEN** a buyer cancels a `Paid` order whose shop voucher was committed, and another whose commit is still owed
- **THEN** `ReleaseReservation` is called once for each with the order id, no commit follows, and nothing is owed afterwards
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cancel_voucher_test.go` `TestCancellingAPaidOrderReleasesItsUsedVoucher`

### Requirement: A cash-on-delivery order's vouchers are committed when it completes

When a cash-on-delivery order (`payment_method` COD or the legacy value 0) moves to `Completed`, by the seller through
`UpdateOrderStatus`, by the buyer through `ConfirmReceipt` or by the system through `AutoCompleteShipped`, `order` SHALL,
after the winning compare-and-set write, call `CommitReservation` for `<order id>` when the order has a `voucher_code` and
for `platform:<checkout id>` when it has a `platform_voucher_code` and a `checkout_id`. A call that loses the
compare-and-set SHALL commit nothing. A commit failure SHALL be logged, SHALL NOT undo or fail the completion, and SHALL be retried by the lifecycle sweep (see "Every voucher call that an order owes is made"). An online
order SHALL NOT be committed here (it commits on `PaymentSettled`). A COD order that is `Cancelled` SHALL NOT be committed.

#### Scenario: Fulfilment: The buyer confirming a COD order commits its voucher
- **WHEN** the buyer calls `ConfirmReceipt` for a `Shipped` COD order that holds a shop voucher and a platform voucher
- **THEN** the order is `Completed` and `CommitReservation` is called once with the order id and once with `platform:<checkout id>`
- **VERIFIED BY**: `order` `internal/order` `TestConfirmReceiptCommitsCODVouchers`

#### Scenario: Fulfilment: The seller completing a COD order commits its voucher
- **WHEN** the seller calls `UpdateOrderStatus` to `Completed` on a `Shipped` COD order that holds a shop voucher
- **THEN** `CommitReservation` is called once with the order id
- **VERIFIED BY**: `order` `internal/order` `TestSellerCompletionCommitsCODVoucher`

#### Scenario: Fulfilment: The auto-complete sweep commits a COD order's voucher
- **WHEN** `AutoCompleteShipped` completes a `Shipped` COD order that holds a shop voucher
- **THEN** `CommitReservation` is called once with the order id, and a second sweep makes no commit call
- **VERIFIED BY**: `order` `internal/order` `TestAutoCompleteCommitsCODVoucherOnce`

#### Scenario: Fulfilment: An online order completing commits nothing
- **WHEN** the buyer calls `ConfirmReceipt` for a `Shipped` online-pay order that holds a shop voucher
- **THEN** the order is `Completed` and no `CommitReservation` call is made
- **VERIFIED BY**: `order` `internal/order` `TestConfirmReceiptOnlineOrderCommitsNothing`

#### Scenario: Fulfilment: A losing completion commits nothing
- **WHEN** the buyer and the system race to complete the same COD order and one loses the compare-and-set
- **THEN** `CommitReservation` is called once in total for the shop voucher
- **VERIFIED BY**: `order` `internal/order` `TestConcurrentCODCompletionCommitsOnce`

#### Scenario: Fulfilment: A commit failure does not undo the completion
- **WHEN** `CommitReservation` fails with a transport error while the buyer confirms a COD order
- **THEN** the call succeeds with the order `Completed`
- **VERIFIED BY**: `order` `internal/order` `TestCODCommitFailureDoesNotFailCompletion`

## REMOVED Requirements

### Requirement: Voucher settlement is durable

**Reason**: A paid order that is cancelled owes a release and no longer keeps its commit (decision D1).

**Migration**: "Every voucher call that an order owes is made" of this capability.
