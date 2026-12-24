## MODIFIED Requirements

### Requirement: Flash holds are released on compensation and cancel

`failAndCompensate` SHALL release every flash hold recorded for the failed attempt (flash-priced lines only, committed or not) through `ReleaseFlashSaleStock`, on a background context and idempotent. Each id SHALL be removed from the saga only after its release succeeded, and the saga SHALL stay PENDING while a flash hold is still recorded for a failed attempt. The reservation sweep SHALL release the recorded flash holds of an attempt still PENDING a full reservation TTL after it started, retry the ones that fail on later ticks, and mark the saga COMPENSATED only when none is left. After the first `UNAVAILABLE` or `DEADLINE_EXCEEDED` from promotion for a voucher or flash hold, that sweep tick SHALL make no further promotion call for unfinished attempts, and SHALL still release their stock and settle the attempts that hold nothing in promotion. It SHALL NOT release the flash holds of a COMPLETED saga. `CancelOrder` SHALL, after winning the cancel claim of an order that owes its flash releases, call `ReleaseFlashSaleStock` for the hold id of every item of the cancelled order, because the order item stores no price source; an id that never had a hold is a no-op in promotion, and a committed hold's units are returned. Placement SHALL store on the order whether it took a flash hold (`orders.flash_held`; empty when that is not known). The write that claims `Cancelled` SHALL also mark the order as owing its flash releases (`orders.flash_release_owed`), unless the order is known to have taken no flash hold; the mark SHALL be cleared only when every release succeeded. The flash release sweep SHALL repeat the releases of orders that still carry the mark and were cancelled at least one release timeout ago. It SHALL run as a component of its own, apart from the reservation sweep, handle at most one batch of 100 orders per tick, stop the tick at the first `UNAVAILABLE` or `DEADLINE_EXCEEDED`, and continue on the next tick after the last order it tried, starting over after the last one. Orders cancelled before the mark existed are not released again. A release error SHALL be logged and SHALL NOT fail the cancel or change the checkout error. With no promotion client, no release call SHALL be made.

#### Scenario: Advertised price: Failed checkout returns its flash holds
- **WHEN** Phase B (domain commit) fails after a flash hold was placed
- **THEN** `ReleaseFlashSaleStock` is called once with that reservation id and the saga is COMPENSATED
- **VERIFIED BY**: `order` `internal/order` `TestFailAndCompensateReleasesFlashHolds`

#### Scenario: Advertised price: Compensation releases flash lines only
- **WHEN** a checkout with one flash-priced and one regular line fails in Phase B
- **THEN** `ReleaseFlashSaleStock` is called once, for the flash line's reservation id
- **VERIFIED BY**: `order` `internal/order` `TestFailAndCompensateReleasesOnlyFlashLines`

#### Scenario: Advertised price: Cancel returns the flash hold
- **WHEN** a buyer cancels a Pending order that has a flash-priced item
- **THEN** `ReleaseFlashSaleStock` is called with the item's hold id and the order is Cancelled
- **VERIFIED BY**: `order` `internal/order` `TestCancelOrderReleasesFlashHold`

#### Scenario: Advertised price: Cancel calls release for every item
- **WHEN** a buyer cancels an order that took a flash hold and has one flash-priced and one regular item
- **THEN** `ReleaseFlashSaleStock` is called once per item and the order is Cancelled
- **VERIFIED BY**: `order` `internal/order` `TestCancelOrderReleasesEveryItem`

#### Scenario: Advertised price: Flash release failure never fails the cancel
- **WHEN** `ReleaseFlashSaleStock` returns an error during CancelOrder
- **THEN** the cancel succeeds, the order is Cancelled, the error is logged and the release stays owed
- **VERIFIED BY**: `order` `internal/order` `TestCancelOrderFlashReleaseErrorStillCancels`

#### Scenario: Advertised price: Cancel of an order that is not Pending or Paid releases nothing
- **WHEN** a buyer cancels a Shipped order
- **THEN** the call is refused with an invalid-status error and no `ReleaseFlashSaleStock` call is made
- **VERIFIED BY**: `order` `internal/order` `TestCancelOrderRefusedNoFlashRelease`

#### Scenario: Advertised price: Cancel of a Paid order releases the committed hold
- **WHEN** a buyer cancels a Paid order that has a flash-priced item
- **THEN** `ReleaseFlashSaleStock` is called with the item's hold id and the order is Cancelled
- **VERIFIED BY**: `order` `internal/order` `TestCancelPaidOrderReleasesCommittedFlashHold`

#### Scenario: Advertised price: Cancelled placed order returns flash units end to end
- **WHEN** a buyer places a flash-priced order for quantity 2 of a campaign with stock_cap 2 (the hold is already committed) and cancels it
- **THEN** `stock_sold` decreases by 2, `GetFlashSaleStock.remaining` is 2 again and a second buyer's flash-priced checkout of quantity 2 succeeds
- **VERIFIED BY**: e2e `features/order/advertised_price.feature` "Advertised price: Cancelled placed order returns flash units end to end"

#### Scenario: Advertised price: A crash after the flash commit is recovered by the sweep
- **WHEN** `order` stops after `CommitFlashSaleStock` succeeded and before the orders are placed, and the sweep runs after the reservation TTL
- **THEN** every committed flash hold of the attempt is released and the saga is COMPENSATED
- **VERIFIED BY**: `order` `internal/order` `TestSweepReleasesFlashHoldsCommittedByACrashedCheckout`

#### Scenario: Advertised price: A crash on the first flash commit is recovered by the sweep
- **WHEN** `order` stops right after the first of two `CommitFlashSaleStock` calls, and the sweep runs after the reservation TTL
- **THEN** both flash holds, recorded before the first commit, are released and the saga is COMPENSATED
- **VERIFIED BY**: `order` `internal/order` `TestSweepReleasesAFlashHoldWhenCheckoutCrashesOnTheFirstCommit`

#### Scenario: Advertised price: A failed flash release keeps the attempt pending
- **WHEN** a checkout with two flash holds fails and the release of one of them fails until `promotion` is back
- **THEN** the saga stays PENDING, each sweep retries only the owed hold, and the saga is COMPENSATED after that release succeeds
- **VERIFIED BY**: `order` `internal/order` `TestFailedFlashReleaseKeepsTheSagaPendingUntilTheSweepReleasesIt`

#### Scenario: Advertised price: The sweep keeps the flash units of a placed order
- **WHEN** the sweep runs a day after a flash-priced order was placed
- **THEN** no `ReleaseFlashSaleStock` call is made for it
- **VERIFIED BY**: `order` `internal/order` `TestSweepNeverReleasesFlashHoldsOfAPlacedOrder`

#### Scenario: Advertised price: A flash release that failed during cancel is retried
- **WHEN** `ReleaseFlashSaleStock` fails during CancelOrder and succeeds on a later sweep
- **THEN** that sweep releases the hold and later sweeps make no further call for the order
- **VERIFIED BY**: `order` `internal/order` `TestSweepRetriesAFlashReleaseThatFailedDuringCancel`

#### Scenario: Advertised price: A cancel that crashed before its flash release is recovered
- **WHEN** `order` stops between the claim to Cancelled and the flash release
- **THEN** a sweep within the release timeout makes no call and a later sweep releases every item's hold once
- **VERIFIED BY**: `order` `internal/order` `TestSweepReleasesFlashHoldsOfACancelThatCrashed`

#### Scenario: Advertised price: Only orders with a flash hold owe a release
- **WHEN** a placed flash-priced order and a placed regular-priced order are cancelled and `order` stops before any release
- **THEN** the flash-priced order is marked as owing its release and the regular-priced one is not
- **VERIFIED BY**: `order` `internal/order` `TestCancelMarksOnlyOrdersThatTookAFlashHold`, `order` `internal/store` `TestCancelMarksOwedByTheFlashHoldWrittenAtPlacement`

#### Scenario: Advertised price: Owed flash releases run one batch per tick
- **WHEN** 103 cancelled orders owe a flash release and the flash release sweep ticks twice
- **THEN** the first tick handles 100 orders and the second the other 3
- **VERIFIED BY**: `order` `internal/order` `TestOwedFlashSweepHandlesOneBatchPerTick`

#### Scenario: Advertised price: Owed flash releases stop when promotion does not answer
- **WHEN** three cancelled orders owe a flash release and `ReleaseFlashSaleStock` answers `UNAVAILABLE` or `DEADLINE_EXCEEDED`
- **THEN** the tick makes one call, and later ticks settle every order once `promotion` answers
- **VERIFIED BY**: `order` `internal/order` `TestOwedFlashSweepStopsAtTheFirstTransportFailure`

#### Scenario: Advertised price: Refused releases do not starve newer orders
- **WHEN** the releases of the 100 oldest owing orders keep failing with a non-transport error
- **THEN** the next tick settles the newer order behind them, and the refused ones are tried again afterwards
- **VERIFIED BY**: `order` `internal/order` `TestOwedFlashSweepIsNotStarvedByRefusedReleases`

#### Scenario: Advertised price: A hanging promotion does not delay the stock sweep
- **WHEN** a tick of the flash release sweep hangs on `promotion`
- **THEN** the reservation sweep keeps ticking
- **VERIFIED BY**: `order` `internal/app` `TestHangingFlashReleasePassDoesNotHoldUpTheStockSweep`

#### Scenario: Advertised price: The stock sweep makes no flash call for cancelled orders
- **WHEN** a cancelled order owes a flash release and the reservation sweep runs
- **THEN** no `ReleaseFlashSaleStock` call is made by that sweep
- **VERIFIED BY**: `order` `internal/order` `TestReservationSweepMakesNoFlashCallForCancelledOrders`

#### Scenario: Advertised price: Cancel of an order without a flash hold makes no promotion call
- **WHEN** a buyer cancels an order that was placed without a flash hold, and another one whose flash hold is not known
- **THEN** `ReleaseFlashSaleStock` is not called for the first and is called for the item of the second
- **VERIFIED BY**: `contexts/ordering/order/internal/order/owed_flash_sweep_test.go` `TestCancelCallsPromotionOnlyForAnOwedFlashRelease`

#### Scenario: Advertised price: A stale checkout sweep calls promotion once while it is down
- **WHEN** promotion answers `UNAVAILABLE` and the sweep finds several attempts that hold vouchers or flash units and one that holds only stock
- **THEN** the tick makes exactly one promotion call, all stock is back and the attempt with only stock is COMPENSATED
- **AND** the other attempts stay PENDING and are COMPENSATED by the first tick after promotion is back
- **VERIFIED BY**: `contexts/ordering/order/internal/order/promotion_outage_sweep_test.go` `TestStaleSagaSweepCallsPromotionOnceWhileItIsDown`

#### Scenario: Advertised price: A refused release is no outage for the stale checkout sweep
- **WHEN** promotion answers `INTERNAL` for the hold of each of three attempts
- **THEN** the tick tries all three
- **VERIFIED BY**: `contexts/ordering/order/internal/order/promotion_outage_sweep_test.go` `TestStaleSagaSweepGoesOnAfterARefusedRelease`
