## MODIFIED Requirements

### Requirement: Preview releases its voucher holds and never commits

`PreviewCheckout` SHALL validate each applied voucher under a reservation id `preview:<buyer id>:<random>` as team-order's service principal and SHALL call `ReleaseReservation` for each right after quoting, best effort. It SHALL never call `CommitReservation` and never `BindReservation`. When voucher resolution fails after some holds were taken, the holds taken so far, and the hold of the call that failed, SHALL be released before the error is returned. A release failure SHALL be logged and SHALL NOT fail the preview.

#### Scenario: Multishop checkout: Preview holds are released and never committed
- **WHEN** a buyer previews a selection with one shop voucher and one platform voucher
- **THEN** two ValidateAndReserve calls carry preview-namespace ids, two ReleaseReservation calls follow and no CommitReservation call is made
- **VERIFIED BY**: team-order `internal/order` `TestPreviewCheckoutReleasesPreviewHoldsNeverCommits_MultishopCheckout`

#### Scenario: Multishop checkout: A preview release failure does not fail the preview
- **WHEN** `ReleaseReservation` fails during a preview
- **THEN** the preview still returns its quote
- **VERIFIED BY**: team-order `internal/order` `TestPreviewCheckoutReleaseErrorIgnored_MultishopCheckout`

#### Scenario: Fulfilment: A preview that fails midway releases the holds already taken
- **WHEN** a buyer previews a selection with a shop voucher and a platform voucher and the promotion service fails the second `ValidateAndReserve` with a transport error
- **THEN** the preview fails with the promotion-unavailable error and `ReleaseReservation` was called for the first hold id and for the failed call's id
- **VERIFIED BY**: team-order `internal/order` `TestPreviewReleasesHoldsTakenBeforeResolutionError`

#### Scenario: Fulfilment: A preview never binds a hold
- **WHEN** a buyer previews a selection with a shop voucher
- **THEN** no `BindReservation` call is made
- **VERIFIED BY**: team-order `internal/order` `TestPreviewCheckoutReleasesPreviewHoldsNeverCommits_MultishopCheckout`

### Requirement: The platform voucher is committed on the first paid order

When an order with a `platform_voucher_code` settles as paid, the payment consumer SHALL call `CommitReservation("platform:<checkout_id>")`; when a cash-on-delivery order with a `platform_voucher_code` completes, `team-order` SHALL make the same call (see the requirement on cash-on-delivery commits in `order-lifecycle-guards`). A repeat for a later paid or completed order of the same checkout SHALL be an idempotent no-op in promotion, so the voucher counts as used once. A commit failure SHALL fail the settle event for retry as the shop voucher commit does. An order without a `platform_voucher_code` SHALL cause no platform commit.

#### Scenario: Multishop checkout: First paid order commits the platform voucher
- **WHEN** the first order of a two-order checkout with a platform voucher settles as paid
- **THEN** CommitReservation is called once with platform:<checkout_id>
- **VERIFIED BY**: team-order `internal/events` `TestSettleCommitsPlatformVoucherOnFirstPaid`

#### Scenario: Multishop checkout: Platform voucher is counted once for two paid orders
- **WHEN** the second order of the same checkout settles after the first
- **THEN** CommitReservation is called again with the same id and the voucher's used count rises once in total
- **VERIFIED BY**: platform-e2e `features/order/multishop_checkout.feature` "Multishop checkout: Platform voucher is counted once for two paid orders"

#### Scenario: Multishop checkout: An order without a platform voucher makes no platform commit
- **WHEN** an order with only a shop voucher settles as paid
- **THEN** only the shop voucher is committed under the order id
- **VERIFIED BY**: team-order `internal/events` `TestSettleNoPlatformCommitWithoutPlatformVoucher`

#### Scenario: Multishop checkout: A platform commit failure is retried
- **WHEN** CommitReservation for the platform voucher fails with a transport error during settle
- **THEN** the consumer returns the error so the event is retried, not acknowledged
- **VERIFIED BY**: team-order `internal/events` `TestSettlePlatformCommitErrorRetried`

#### Scenario: Fulfilment: A completed COD order commits the platform voucher once
- **WHEN** two COD orders of one checkout with a platform voucher both reach Completed
- **THEN** `CommitReservation` is called with `platform:<checkout_id>` for each completion and promotion counts the voucher used once
- **VERIFIED BY**: team-order `internal/order` `TestCODCompletionsCommitPlatformVoucherIdempotently`

## ADDED Requirements

### Requirement: Voucher holds are bound to their order before placement

Before `PlaceOrders` runs, once stock is committed and the quote is fixed, `team-order` SHALL call `BindReservation(reservation_id, order_id)` as its service principal for each voucher hold the checkout took, using the order ids generated for the seller groups before any hold was taken: the shop hold `<order id>` of every group whose voucher was applied, bound to that order, and the platform hold `platform:<checkout id>` once, bound to the first order of the checkout. `bound=true` for a hold already bound to the same order SHALL count as bound; promotion answers `FAILED_PRECONDITION` for a released hold or a hold bound to another order. When any bind fails, the checkout SHALL fail as any other saga step does: no order is placed, stock, flash holds and all voucher holds (bound or not) are released by compensation, and the buyer receives `UNAVAILABLE` for a transport error or the voucher-rejected error for `FAILED_PRECONDITION`. When `PlaceOrders` fails after binding, compensation SHALL release the bound holds. A checkout with no voucher SHALL make no `BindReservation` call, and a replay through the idempotency key SHALL NOT bind again.

#### Scenario: Fulfilment: Every voucher hold is bound before placement
- **WHEN** a buyer checks out two orders of one checkout with a shop voucher on the first and a platform voucher on the checkout
- **THEN** `BindReservation` is called once with the first order's id as both reservation id and order id, and once with `platform:<checkout id>` and the first order's id, each before `PlaceOrders` is called
- **VERIFIED BY**: team-order `internal/order` `TestCreateOrdersBindsEveryVoucherHoldBeforePlacement`

#### Scenario: Fulfilment: A checkout without a voucher binds nothing
- **WHEN** a buyer checks out with no voucher
- **THEN** no `BindReservation` call is made
- **VERIFIED BY**: team-order `internal/order` `TestCreateOrdersWithoutVoucherMakesNoBind`

#### Scenario: Fulfilment: A bind failure fails the checkout through compensation
- **WHEN** `BindReservation` fails with a transport error
- **THEN** the call fails with `unavailable`, no order exists for the buyer, each listing's stock equals its value before the checkout, `ReleaseReservation` was called for each voucher hold, `PlaceOrders` was never called and the saga is compensated
- **VERIFIED BY**: team-order `internal/order` `TestCreateOrdersBindFailureCompensates`

#### Scenario: Fulfilment: A hold released or bound elsewhere is refused
- **WHEN** promotion answers `BindReservation` with `FAILED_PRECONDITION` for the shop hold
- **THEN** the checkout fails with the voucher-rejected error, no order is placed and every hold is released
- **VERIFIED BY**: team-order `internal/order` `TestCreateOrdersBindRefusedFailsCheckout`

#### Scenario: Fulfilment: A placement failure after binding releases the bound holds
- **WHEN** `PlaceOrders` fails definitively after every hold was bound
- **THEN** `ReleaseReservation` is called for each bound hold and no order exists
- **VERIFIED BY**: team-order `internal/order` `TestCreateOrdersPlacementFailureReleasesBoundHolds`

#### Scenario: Fulfilment: An already bound hold counts as bound
- **WHEN** promotion answers `BindReservation` with `bound=true` for a hold bound earlier to the same order
- **THEN** the checkout succeeds and returns its orders
- **VERIFIED BY**: team-order `internal/order` `TestCreateOrdersAlreadyBoundHoldIsAccepted`

#### Scenario: Fulfilment: A replayed checkout does not bind again
- **WHEN** the buyer repeats a completed checkout with the same idempotency key
- **THEN** the same orders are returned and no further `BindReservation` call is made
- **VERIFIED BY**: team-order `internal/order` `TestIdempotentReplayDoesNotBindAgain`

### Requirement: Voucher holds of a checkout that placed no order are released durably

Before the first `BindReservation` call, `team-order` SHALL record the reservation ids of every voucher hold the checkout took on the saga row. A recorded hold SHALL stay recorded until a `ReleaseReservation` call for it succeeds or the checkout's orders are placed. When compensation cannot release a recorded hold, or the process stops between binding and placement, or placement ends with an unknown outcome and no order row exists, the lifecycle sweep SHALL release the recorded holds of every saga that is not completed and has no order row, and SHALL clear each hold only after its release succeeded. A promotion answer of `released=false` for a hold already released or committed SHALL count as released.

#### Scenario: Fulfilment: A failed release at compensation is retried by the sweep
- **WHEN** a bind failure triggers compensation and `ReleaseReservation` fails for the shop hold
- **THEN** the saga row still records that hold, and the next lifecycle sweep calls `ReleaseReservation` for it and clears it once the call succeeds
- **VERIFIED BY**: team-order `internal/order` `TestSweepReleasesVoucherHoldsLeftByCompensation`

#### Scenario: Fulfilment: A checkout that stopped after binding has its holds released
- **WHEN** a saga recorded and bound its voucher holds and no order row exists for it after the stale-saga window
- **THEN** the lifecycle sweep releases every recorded hold and the saga ends compensated only after all of them are released
- **VERIFIED BY**: team-order `internal/order` `TestSweepReleasesBoundHoldsOfStaleSagaWithoutOrders`

#### Scenario: Fulfilment: A completed checkout keeps its holds
- **WHEN** a checkout placed its orders
- **THEN** no recorded hold of that saga is released by the sweep
- **VERIFIED BY**: team-order `internal/order` `TestSweepKeepsHoldsOfCompletedSaga`

### Requirement: A commit or release refusal from promotion is treated as settled with a warning

When `CommitReservation` answers `committed=false` or `ReleaseReservation` answers `released=false`, `team-order` SHALL treat the settlement as done, clear the settle marker and log a warning without raw ids; a transport error SHALL leave the marker set for the sweep.

#### Scenario: Fulfilment: A refused commit clears the marker with a warning
- **WHEN** the sweep commits an order's voucher and promotion answers `committed=false`
- **THEN** the order's `voucher_settle_state` is 0 and a warning is logged
- **VERIFIED BY**: team-order `internal/order` `TestSweepTreatsRefusedCommitAsSettled`
