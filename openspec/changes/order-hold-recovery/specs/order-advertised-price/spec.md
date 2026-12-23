## MODIFIED Requirements

### Requirement: Flash-priced lines hold campaign stock in Phase A

For each flash-priced line, `reserveGroup` SHALL call `ReserveFlashSaleStock` after the domain stock reservation, with `reservation_id` = `<order id>:<listing id>:<variant id>` (the seller group's pre-generated order id; empty variant segment for a listing line), the campaign id, listing id, variant id, `quantity` = the line quantity and `expected_sale_price` = the charged unit price. One call SHALL cover the whole line quantity. A response with `reserved=false` SHALL fail the checkout with `FAILED_PRECONDITION` "price changed", release every hold of the attempt (domain stock and flash holds), re-price the refused line to the regular price and re-price any other differing line to its current price. Regular-priced lines SHALL make no hold call. Voucher holds SHALL be taken after the flash holds of every group, so a refused flash hold leaves no voucher hold; `ValidateAndReserve` SHALL receive the flash-priced items subtotal as `cart_subtotal`.

#### Scenario: Advertised price: Flash line takes one hold for its full quantity
- **WHEN** a buyer checks out quantity 3 of a flash-priced line
- **THEN** exactly one `ReserveFlashSaleStock` call is made with quantity 3, `expected_sale_price` equal to the sale price and the reservation id `<order id>:<listing id>:<variant id>`
- **VERIFIED BY**: team-order `internal/order` `TestCheckoutFlashHoldOnePerLineFullQuantity`

#### Scenario: Advertised price: Regular line makes no hold call
- **WHEN** a buyer checks out a line priced at its regular price with no active campaign
- **THEN** no `ReserveFlashSaleStock` call is made
- **VERIFIED BY**: team-order `internal/order` `TestCheckoutRegularLineNoFlashHold`

#### Scenario: Advertised price: Refused hold is a price change and releases everything
- **WHEN** a checkout with a voucher and two flash-priced lines is refused (`reserved=false`) on the second hold
- **THEN** CreateOrder returns `FAILED_PRECONDITION` "price changed", the first flash hold and the domain reservations are released, no voucher hold was taken, the refused line's cart unit_price equals its regular price and no order exists
- **VERIFIED BY**: team-order `internal/order` `TestCheckoutRefusedFlashHoldPriceChangedReleasesAll`

#### Scenario: Advertised price: Voucher is computed on the flash-priced subtotal
- **WHEN** a buyer checks out quantity 2 of a line at flash price 350000 with a voucher code
- **THEN** `ValidateAndReserve` receives `cart_subtotal` 700000
- **VERIFIED BY**: team-order `internal/order` `TestCheckoutVoucherReservedOnFlashSubtotal`

#### Scenario: Advertised price: Hold call never carries the buyer principal
- **WHEN** a buyer's checkout places a flash hold
- **THEN** the outgoing `ReserveFlashSaleStock` call carries scope `promotion.reserve` as principal `service-team-order` and not the buyer's principal id
- **VERIFIED BY**: team-order `internal/upstream` `TestServiceFlashClientSendsServicePrincipal`

#### Scenario: Advertised price: Concurrent buyers cannot exceed the campaign cap end to end
- **WHEN** two buyers each check out quantity 3 of a listing whose campaign has stock_cap 4 and both calls overlap
- **THEN** exactly one order is created at the flash price and the other call fails with `failed_precondition` "price changed"
- **VERIFIED BY**: `team-promotion/internal/store/flashsale_hold_test.go` `TestPostgresFlashHoldConcurrentCap`, `contexts/ordering/order/internal/order/flashprice_test.go` `TestCheckoutRefusedFlashHoldPriceChangedReleasesAll`

### Requirement: Flash holds are committed in Phase B

Before `commitDomainReservations` runs, `runCheckout` SHALL store the reservation ids of the attempt's flash holds on its saga (`order_sagas.flash_holds`) and then call `CommitFlashSaleStock(reservation_id)` for every flash hold of the attempt, so a flash commit failure leaves the domain reservations uncommitted. A commit error or `committed=false` SHALL fail the attempt through the existing compensation path: `failAndCompensate` runs and CreateOrder returns `UNAVAILABLE`. When the ids cannot be stored, no hold SHALL be committed and the checkout SHALL fail. A domain commit failure after the flash commits SHALL release those flash holds (committed units are returned) through `failAndCompensate`. The consumer on OrderPaid SHALL NOT call any flash RPC. Every checkout attempt SHALL generate fresh order ids, so a reservation id is never reused after its hold was released.

#### Scenario: Advertised price: Flash hold is committed before the order exists
- **WHEN** a checkout with one flash-priced line reaches Phase B
- **THEN** `CommitFlashSaleStock` is called once with the line's reservation id before `commitDomainReservations` and before `PlaceOrders` run
- **VERIFIED BY**: team-order `internal/order` `TestCheckoutCommitsFlashHoldInPhaseB`

#### Scenario: Advertised price: Flash commit failure compensates with domain stock uncommitted
- **WHEN** `CommitFlashSaleStock` returns an error in Phase B
- **THEN** CreateOrder returns `UNAVAILABLE`, no domain commit call was made, every flash hold and domain reservation is released, the saga is COMPENSATED and no order exists
- **VERIFIED BY**: team-order `internal/order` `TestCheckoutFlashCommitErrorCompensates`

#### Scenario: Advertised price: Domain commit failure releases committed flash holds
- **WHEN** the flash commit succeeds and `commitDomainReservations` then fails
- **THEN** CreateOrder fails, `ReleaseFlashSaleStock` is called for the committed hold, the saga is COMPENSATED and no order exists
- **VERIFIED BY**: team-order `internal/order` `TestCheckoutDomainCommitFailureReleasesCommittedFlashHold`

#### Scenario: Advertised price: Uncommitted result is refused
- **WHEN** `CommitFlashSaleStock` returns `committed=false` in Phase B
- **THEN** CreateOrder returns `UNAVAILABLE` and no order exists
- **VERIFIED BY**: team-order `internal/order` `TestCheckoutFlashCommitFalseCompensates`

#### Scenario: Advertised price: Regular-only checkout makes no commit call
- **WHEN** a buyer checks out lines that are all regular-priced
- **THEN** no `CommitFlashSaleStock` call is made
- **VERIFIED BY**: team-order `internal/order` `TestCheckoutRegularLineNoFlashCommit`

#### Scenario: Advertised price: Payment settlement makes no flash call
- **WHEN** a PaymentSettled(PAID) event moves an order with a flash-priced item to Paid
- **THEN** no flash RPC is called by the consumer
- **VERIFIED BY**: team-order `internal/events` `TestPaymentConsumerMakesNoFlashCall`

#### Scenario: Advertised price: A retry uses fresh reservation ids
- **WHEN** a buyer retries a checkout after a refused one
- **THEN** the retry's flash `reservation_id` differs from the refused attempt's
- **VERIFIED BY**: team-order `internal/order` `TestCheckoutRetryUsesFreshFlashReservationIDs`

#### Scenario: Advertised price: Placing a flash-priced order grows stock_sold end to end
- **WHEN** a buyer places a flash-priced order of quantity 2
- **THEN** the campaign's `stock_sold` is 2 higher without waiting for payment
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/order/advertised_price.feature` `Advertised price: Flash price is visible end to end after add-to-cart`

### Requirement: Flash holds are released on compensation and cancel

`failAndCompensate` SHALL release every flash hold recorded for the failed attempt (flash-priced lines only, committed or not) through `ReleaseFlashSaleStock`, on a background context and idempotent. Each id SHALL be removed from the saga only after its release succeeded, and the saga SHALL stay PENDING while a flash hold is still recorded for a failed attempt. The reservation sweep SHALL release the recorded flash holds of an attempt still PENDING a full reservation TTL after it started, retry the ones that fail on later ticks, and mark the saga COMPENSATED only when none is left. It SHALL NOT release the flash holds of a COMPLETED saga. `CancelOrder` SHALL, after winning the cancel claim, call `ReleaseFlashSaleStock` for the hold id of every item of the cancelled order, because the order item stores no price source; an id that never had a hold is a no-op in promotion, and a committed hold's units are returned. Placement SHALL store on the order whether it took a flash hold (`orders.flash_held`; empty when that is not known). The write that claims `Cancelled` SHALL also mark the order as owing its flash releases (`orders.flash_release_owed`), unless the order is known to have taken no flash hold; the mark SHALL be cleared only when every release succeeded. The flash release sweep SHALL repeat the releases of orders that still carry the mark and were cancelled at least one release timeout ago. It SHALL run as a component of its own, apart from the reservation sweep, handle at most one batch of 100 orders per tick, stop the tick at the first `UNAVAILABLE` or `DEADLINE_EXCEEDED`, and continue on the next tick after the last order it tried, starting over after the last one. Orders cancelled before the mark existed are not released again. A release error SHALL be logged and SHALL NOT fail the cancel or change the checkout error. With no promotion client, no release call SHALL be made.

#### Scenario: Advertised price: Failed checkout returns its flash holds
- **WHEN** Phase B (domain commit) fails after a flash hold was placed
- **THEN** `ReleaseFlashSaleStock` is called once with that reservation id and the saga is COMPENSATED
- **VERIFIED BY**: team-order `internal/order` `TestFailAndCompensateReleasesFlashHolds`

#### Scenario: Advertised price: Compensation releases flash lines only
- **WHEN** a checkout with one flash-priced and one regular line fails in Phase B
- **THEN** `ReleaseFlashSaleStock` is called once, for the flash line's reservation id
- **VERIFIED BY**: team-order `internal/order` `TestFailAndCompensateReleasesOnlyFlashLines`

#### Scenario: Advertised price: Cancel returns the flash hold
- **WHEN** a buyer cancels a Pending order that has a flash-priced item
- **THEN** `ReleaseFlashSaleStock` is called with the item's hold id and the order is Cancelled
- **VERIFIED BY**: team-order `internal/order` `TestCancelOrderReleasesFlashHold`

#### Scenario: Advertised price: Cancel calls release for every item
- **WHEN** a buyer cancels an order with one flash-priced and one regular item
- **THEN** `ReleaseFlashSaleStock` is called once per item and the order is Cancelled
- **VERIFIED BY**: team-order `internal/order` `TestCancelOrderReleasesEveryItem`

#### Scenario: Advertised price: Flash release failure never fails the cancel
- **WHEN** `ReleaseFlashSaleStock` returns an error during CancelOrder
- **THEN** the cancel succeeds, the order is Cancelled, the error is logged and the release stays owed
- **VERIFIED BY**: team-order `internal/order` `TestCancelOrderFlashReleaseErrorStillCancels`

#### Scenario: Advertised price: Cancel of an order that is not Pending or Paid releases nothing
- **WHEN** a buyer cancels a Shipped order
- **THEN** the call is refused with an invalid-status error and no `ReleaseFlashSaleStock` call is made
- **VERIFIED BY**: team-order `internal/order` `TestCancelOrderRefusedNoFlashRelease`

#### Scenario: Advertised price: Cancel of a Paid order releases the committed hold
- **WHEN** a buyer cancels a Paid order that has a flash-priced item
- **THEN** `ReleaseFlashSaleStock` is called with the item's hold id and the order is Cancelled
- **VERIFIED BY**: team-order `internal/order` `TestCancelPaidOrderReleasesCommittedFlashHold`

#### Scenario: Advertised price: Cancelled placed order returns flash units end to end
- **WHEN** a buyer places a flash-priced order for quantity 2 of a campaign with stock_cap 2 (the hold is already committed) and cancels it
- **THEN** `stock_sold` decreases by 2, `GetFlashSaleStock.remaining` is 2 again and a second buyer's flash-priced checkout of quantity 2 succeeds
- **VERIFIED BY**: platform-e2e `features/order/advertised_price.feature` "Advertised price: Cancelled placed order returns flash units end to end"

#### Scenario: Advertised price: A crash after the flash commit is recovered by the sweep
- **WHEN** team-order stops after `CommitFlashSaleStock` succeeded and before the orders are placed, and the sweep runs after the reservation TTL
- **THEN** every committed flash hold of the attempt is released and the saga is COMPENSATED
- **VERIFIED BY**: team-order `internal/order` `TestSweepReleasesFlashHoldsCommittedByACrashedCheckout`

#### Scenario: Advertised price: A crash on the first flash commit is recovered by the sweep
- **WHEN** team-order stops right after the first of two `CommitFlashSaleStock` calls, and the sweep runs after the reservation TTL
- **THEN** both flash holds, recorded before the first commit, are released and the saga is COMPENSATED
- **VERIFIED BY**: team-order `internal/order` `TestSweepReleasesAFlashHoldWhenCheckoutCrashesOnTheFirstCommit`

#### Scenario: Advertised price: A failed flash release keeps the attempt pending
- **WHEN** a checkout with two flash holds fails and the release of one of them fails until team-promotion is back
- **THEN** the saga stays PENDING, each sweep retries only the owed hold, and the saga is COMPENSATED after that release succeeds
- **VERIFIED BY**: team-order `internal/order` `TestFailedFlashReleaseKeepsTheSagaPendingUntilTheSweepReleasesIt`

#### Scenario: Advertised price: The sweep keeps the flash units of a placed order
- **WHEN** the sweep runs a day after a flash-priced order was placed
- **THEN** no `ReleaseFlashSaleStock` call is made for it
- **VERIFIED BY**: team-order `internal/order` `TestSweepNeverReleasesFlashHoldsOfAPlacedOrder`

#### Scenario: Advertised price: A flash release that failed during cancel is retried
- **WHEN** `ReleaseFlashSaleStock` fails during CancelOrder and succeeds on a later sweep
- **THEN** that sweep releases the hold and later sweeps make no further call for the order
- **VERIFIED BY**: team-order `internal/order` `TestSweepRetriesAFlashReleaseThatFailedDuringCancel`

#### Scenario: Advertised price: A cancel that crashed before its flash release is recovered
- **WHEN** team-order stops between the claim to Cancelled and the flash release
- **THEN** a sweep within the release timeout makes no call and a later sweep releases every item's hold once
- **VERIFIED BY**: team-order `internal/order` `TestSweepReleasesFlashHoldsOfACancelThatCrashed`

#### Scenario: Advertised price: Only orders with a flash hold owe a release
- **WHEN** a placed flash-priced order and a placed regular-priced order are cancelled and team-order stops before any release
- **THEN** the flash-priced order is marked as owing its release and the regular-priced one is not
- **VERIFIED BY**: team-order `internal/order` `TestCancelMarksOnlyOrdersThatTookAFlashHold`, team-order `internal/store` `TestCancelMarksOwedByTheFlashHoldWrittenAtPlacement`

#### Scenario: Advertised price: Owed flash releases run one batch per tick
- **WHEN** 103 cancelled orders owe a flash release and the flash release sweep ticks twice
- **THEN** the first tick handles 100 orders and the second the other 3
- **VERIFIED BY**: team-order `internal/order` `TestOwedFlashSweepHandlesOneBatchPerTick`

#### Scenario: Advertised price: Owed flash releases stop when promotion does not answer
- **WHEN** three cancelled orders owe a flash release and `ReleaseFlashSaleStock` answers `UNAVAILABLE` or `DEADLINE_EXCEEDED`
- **THEN** the tick makes one call, and later ticks settle every order once team-promotion answers
- **VERIFIED BY**: team-order `internal/order` `TestOwedFlashSweepStopsAtTheFirstTransportFailure`

#### Scenario: Advertised price: Refused releases do not starve newer orders
- **WHEN** the releases of the 100 oldest owing orders keep failing with a non-transport error
- **THEN** the next tick settles the newer order behind them, and the refused ones are tried again afterwards
- **VERIFIED BY**: team-order `internal/order` `TestOwedFlashSweepIsNotStarvedByRefusedReleases`

#### Scenario: Advertised price: A hanging promotion does not delay the stock sweep
- **WHEN** a tick of the flash release sweep hangs on team-promotion
- **THEN** the reservation sweep keeps ticking
- **VERIFIED BY**: team-order `internal/app` `TestHangingFlashReleasePassDoesNotHoldUpTheStockSweep`

#### Scenario: Advertised price: The stock sweep makes no flash call for cancelled orders
- **WHEN** a cancelled order owes a flash release and the reservation sweep runs
- **THEN** no `ReleaseFlashSaleStock` call is made by that sweep
- **VERIFIED BY**: team-order `internal/order` `TestReservationSweepMakesNoFlashCallForCancelledOrders`
