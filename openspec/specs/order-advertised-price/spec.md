# order-advertised-price Specification

## Purpose
`order` charges the advertised flash price: it prices cart lines at the active flash price, refuses changed prices at checkout, and holds, commits and releases flash stock with the saga.

## Requirements

### Requirement: Checkout re-resolves every line and refuses a price change

Before creating the saga or reserving any stock, voucher or flash hold, `CreateOrdersFromCart` SHALL load each selected line's listing from `listing` and resolve its current price with the same rule as AddToCart (one `GetActiveFlashSale` per distinct listing). When any selected line's cart unit_price differs from its current price (higher or lower), the call SHALL fail with `FAILED_PRECONDITION` and the message "price changed", SHALL update each differing cart line's unit_price to its current price, and SHALL hold nothing. A line SHALL be priced entirely at the flash price or entirely at the regular price; it is never split. A line whose cart price equals its current price SHALL proceed unchanged. With an idempotency key, the key SHALL be freed so the retry runs.

#### Scenario: Advertised price: Ended sale refuses checkout and re-prices the cart
- **WHEN** a buyer checks out a cart line priced 350000 after its campaign ended (regular price 500000)
- **THEN** CreateOrder returns `FAILED_PRECONDITION` "price changed", the cart line unit_price is 500000, and no reservation, voucher hold or flash hold exists for the attempt
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutEndedSaleRefusedAndRepriced`

#### Scenario: Advertised price: Sale started after add-to-cart refuses checkout
- **WHEN** a buyer checks out a cart line priced 500000 after a campaign with sale_price 350000 became active for it
- **THEN** CreateOrder returns `FAILED_PRECONDITION` "price changed" and the cart line unit_price is 350000
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutSaleStartedRefusedAndRepriced`

#### Scenario: Advertised price: Retry after the re-price places the order at the new price
- **WHEN** a buyer calls CreateOrder again after a "price changed" refusal without changing the cart
- **THEN** the order is created and its item unit_price equals the re-priced cart unit_price
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutRetryAfterRepriceSucceeds`

#### Scenario: Advertised price: Matching flash price proceeds at the flash price
- **WHEN** a buyer checks out a line priced 350000 whose campaign is still active with sale_price 350000 and enough remaining stock
- **THEN** the order item unit_price is 350000, items_subtotal is 350000 times the quantity, and total_amount equals items_subtotal plus shipping_fee minus discount_amount
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutChargesFlashPrice`

#### Scenario: Advertised price: One changed line refuses the whole checkout
- **WHEN** a buyer checks out two lines of which only the second changed price
- **THEN** CreateOrder returns `FAILED_PRECONDITION` "price changed", the second cart line is re-priced, the first line is unchanged, and no order exists
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutOneChangedLineRefusesAll`

#### Scenario: Advertised price: Refused checkout frees the idempotency key
- **WHEN** a keyed checkout is refused with "price changed" and the buyer retries with the same key after the re-price
- **THEN** the retry creates the order
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutPriceChangedFreesIdempotencyKey`

#### Scenario: Advertised price: Another buyer's cart is never re-priced
- **WHEN** a refused checkout re-prices the cart of buyer "b1" while buyer "b2" holds the same listing in the cart
- **THEN** the "b2" cart line unit_price is unchanged
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutRepriceScopedToBuyer`

#### Scenario: Advertised price: Checkout maps price changed to FAILED_PRECONDITION
- **WHEN** the service returns `ErrPriceChanged`
- **THEN** the CreateOrder handler returns code `FailedPrecondition` with message exactly "price changed"
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderPriceChangedFailedPrecondition`

#### Scenario: Advertised price: Ended sale is refused end to end and the retry is charged the regular price
- **WHEN** a buyer carts a flash-priced listing, the campaign is switched off, and the buyer calls CreateOrder, then GetCart, then CreateOrder again
- **THEN** the first call fails with `failed_precondition` "price changed", the cart shows the regular price, and the second call returns an order whose item unit_price is the regular price
- **VERIFIED BY**: `contexts/ordering/order/internal/order/flashprice_test.go` `TestCheckoutEndedSaleRefusedAndRepriced`; `contexts/ordering/order/internal/rpc/flashprice_test.go` `TestCreateOrderPriceChangedFailedPrecondition`; `contexts/ordering/order/internal/order/flashprice_test.go` `TestCheckoutRetryAfterRepriceSucceeds`

### Requirement: Flash-priced lines hold campaign stock in Phase A

For each flash-priced line, `reserveGroup` SHALL call `ReserveFlashSaleStock` after the domain stock reservation, with `reservation_id` = `<order id>:<listing id>:<variant id>` (the seller group's pre-generated order id; empty variant segment for a listing line), the campaign id, listing id, variant id, `quantity` = the line quantity and `expected_sale_price` = the charged unit price. One call SHALL cover the whole line quantity. A response with `reserved=false` SHALL fail the checkout with `FAILED_PRECONDITION` "price changed", release every hold of the attempt (domain stock and flash holds), re-price the refused line to the regular price and re-price any other differing line to its current price. Regular-priced lines SHALL make no hold call. Voucher holds SHALL be taken after the flash holds of every group, so a refused flash hold leaves no voucher hold; `ValidateAndReserve` SHALL receive the flash-priced items subtotal as `cart_subtotal`.

#### Scenario: Advertised price: Flash line takes one hold for its full quantity
- **WHEN** a buyer checks out quantity 3 of a flash-priced line
- **THEN** exactly one `ReserveFlashSaleStock` call is made with quantity 3, `expected_sale_price` equal to the sale price and the reservation id `<order id>:<listing id>:<variant id>`
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutFlashHoldOnePerLineFullQuantity`

#### Scenario: Advertised price: Regular line makes no hold call
- **WHEN** a buyer checks out a line priced at its regular price with no active campaign
- **THEN** no `ReserveFlashSaleStock` call is made
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutRegularLineNoFlashHold`

#### Scenario: Advertised price: Refused hold is a price change and releases everything
- **WHEN** a checkout with a voucher and two flash-priced lines is refused (`reserved=false`) on the second hold
- **THEN** CreateOrder returns `FAILED_PRECONDITION` "price changed", the first flash hold and the domain reservations are released, no voucher hold was taken, the refused line's cart unit_price equals its regular price and no order exists
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutRefusedFlashHoldPriceChangedReleasesAll`

#### Scenario: Advertised price: Voucher is computed on the flash-priced subtotal
- **WHEN** a buyer checks out quantity 2 of a line at flash price 350000 with a voucher code
- **THEN** `ValidateAndReserve` receives `cart_subtotal` 700000
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutVoucherReservedOnFlashSubtotal`

#### Scenario: Advertised price: Hold call never carries the buyer principal
- **WHEN** a buyer's checkout places a flash hold
- **THEN** the outgoing `ReserveFlashSaleStock` call carries scope `promotion.reserve` as principal `service-order` and not the buyer's principal id
- **VERIFIED BY**: `order` `internal/upstream` `TestServiceFlashClientSendsServicePrincipal`

#### Scenario: Advertised price: Concurrent buyers cannot exceed the campaign cap end to end
- **WHEN** two buyers each check out quantity 3 of a listing whose campaign has stock_cap 4 and both calls overlap
- **THEN** exactly one order is created at the flash price and the other call fails with `failed_precondition` "price changed"
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/flashsale_hold_test.go` `TestPostgresFlashHoldConcurrentCap`, `contexts/ordering/order/internal/order/flashprice_test.go` `TestCheckoutRefusedFlashHoldPriceChangedReleasesAll`

### Requirement: Flash holds are committed in Phase B

Before `commitDomainReservations` runs, `runCheckout` SHALL store the reservation ids of the attempt's flash holds on its saga (`order_sagas.flash_holds`) and then call `CommitFlashSaleStock(reservation_id)` for every flash hold of the attempt, so a flash commit failure leaves the domain reservations uncommitted. A commit error or `committed=false` SHALL fail the attempt through the existing compensation path: `failAndCompensate` runs and CreateOrder returns `UNAVAILABLE`. When the ids cannot be stored, no hold SHALL be committed and the checkout SHALL fail. A domain commit failure after the flash commits SHALL release those flash holds (committed units are returned) through `failAndCompensate`. The consumer on OrderPaid SHALL NOT call any flash RPC. Every checkout attempt SHALL generate fresh order ids, so a reservation id is never reused after its hold was released.

#### Scenario: Advertised price: Flash hold is committed before the order exists
- **WHEN** a checkout with one flash-priced line reaches Phase B
- **THEN** `CommitFlashSaleStock` is called once with the line's reservation id before `commitDomainReservations` and before `PlaceOrders` run
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutCommitsFlashHoldInPhaseB`

#### Scenario: Advertised price: Flash commit failure compensates with domain stock uncommitted
- **WHEN** `CommitFlashSaleStock` returns an error in Phase B
- **THEN** CreateOrder returns `UNAVAILABLE`, no domain commit call was made, every flash hold and domain reservation is released, the saga is COMPENSATED and no order exists
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutFlashCommitErrorCompensates`

#### Scenario: Advertised price: Domain commit failure releases committed flash holds
- **WHEN** the flash commit succeeds and `commitDomainReservations` then fails
- **THEN** CreateOrder fails, `ReleaseFlashSaleStock` is called for the committed hold, the saga is COMPENSATED and no order exists
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutDomainCommitFailureReleasesCommittedFlashHold`

#### Scenario: Advertised price: Uncommitted result is refused
- **WHEN** `CommitFlashSaleStock` returns `committed=false` in Phase B
- **THEN** CreateOrder returns `UNAVAILABLE` and no order exists
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutFlashCommitFalseCompensates`

#### Scenario: Advertised price: Regular-only checkout makes no commit call
- **WHEN** a buyer checks out lines that are all regular-priced
- **THEN** no `CommitFlashSaleStock` call is made
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutRegularLineNoFlashCommit`

#### Scenario: Advertised price: Payment settlement makes no flash call
- **WHEN** a PaymentSettled(PAID) event moves an order with a flash-priced item to Paid
- **THEN** no flash RPC is called by the consumer
- **VERIFIED BY**: `order` `internal/events` `TestPaymentConsumerMakesNoFlashCall`

#### Scenario: Advertised price: A retry uses fresh reservation ids
- **WHEN** a buyer retries a checkout after a refused one
- **THEN** the retry's flash `reservation_id` differs from the refused attempt's
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutRetryUsesFreshFlashReservationIDs`

#### Scenario: Advertised price: Placing a flash-priced order grows stock_sold end to end
- **WHEN** a buyer places a flash-priced order of quantity 2
- **THEN** the campaign's `stock_sold` is 2 higher without waiting for payment
- **VERIFIED BY**: `e2e/tests/e2e/features/order/advertised_price.feature` `Advertised price: Cancelled placed order returns flash units end to end`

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

### Requirement: Flash RPCs are sent as order's service principal

`upstream.DialAll` SHALL return a client set whose `Flash` client sends `ReserveFlashSaleStock`, `CommitFlashSaleStock` and `ReleaseFlashSaleStock` with `x-principal-id=service-order`, `x-principal-type=service` and scope `promotion.reserve`, replacing any forwarded caller principal, and SHALL leave `GetActiveFlashSale` with the forwarded principal. `UPSTREAM_PROMOTION_ADDR` SHALL be required in every ENV, so the client set always exists.

#### Scenario: Advertised price: Hold RPCs carry the service principal
- **WHEN** the wrapped flash client sends a reserve, a commit and a release inside a buyer's request context
- **THEN** each outgoing call carries principal id `service-order`, type `service` and scope `promotion.reserve`, and not the buyer's id
- **VERIFIED BY**: `order` `internal/upstream` `TestServiceFlashClientSendsServicePrincipal`

#### Scenario: Advertised price: Price read keeps the forwarded principal
- **WHEN** the wrapped flash client sends `GetActiveFlashSale` inside a buyer's request context
- **THEN** the outgoing call carries the buyer's principal unchanged
- **VERIFIED BY**: `order` `internal/upstream` `TestServiceFlashClientReadNotWrapped`

#### Scenario: Advertised price: Unset promotion address yields no client
- **WHEN** `config.Load()` runs with `UPSTREAM_PROMOTION_ADDR` unset in any ENV
- **THEN** it returns an error naming `UPSTREAM_PROMOTION_ADDR`, so `DialAll` is never reached with an empty address
- **VERIFIED BY**: `order` `internal/config` `TestUpstreamAddressesRequiredInEveryEnv`

#### Scenario: Advertised price: A buyer token cannot reserve flash stock end to end
- **WHEN** a buyer token calls `ReserveFlashSaleStock` directly through the gateway
- **THEN** the call is refused with `permission_denied`, `not_found` or `unimplemented` and `GetFlashSaleStock.remaining` is unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/flashsale_hold_test.go` `TestFlashHoldRPCsAreServiceOnly`

### Requirement: AddToCart prices a line at the active flash price through a required promotion client

`CartService.AddToCart` SHALL resolve the unit price of the added line with one `FlashSaleService.GetActiveFlashSale(listing_id)` call. The unit price SHALL be the campaign `sale_price` when the campaign is active, its `variant_id` is empty or equals the line's variant_id, and `0 < sale_price < regular price` (the listing price, or the variant price when the variant price is above 0). In every other case the unit price SHALL be the regular price. When the call fails, the unit price SHALL be the regular price. `order` SHALL always be built with a promotion flash client: the constructor of the cart service SHALL return an error for a nil client, and `UPSTREAM_PROMOTION_ADDR` SHALL be required in a strict ENV. `Reorder` SHALL price each re-added item through the same path.

#### Scenario: Advertised price: Listing-wide flash price is added to the cart
- **WHEN** a buyer adds quantity 2 of a listing priced 500000 with an active campaign of empty variant_id and sale_price 350000
- **THEN** the cart line unit_price is 350000 and the cart subtotal is 700000
- **VERIFIED BY**: `order` `internal/order` `TestAddToCartFlashPriceListingWide`

#### Scenario: Advertised price: Variant campaign prices only its variant
- **WHEN** a buyer adds variant "v1" and variant "v2" of one listing, and the active campaign names variant "v1" with sale_price 300000 (regular 400000)
- **THEN** the "v1" line unit_price is 300000 and the "v2" line unit_price is 400000
- **VERIFIED BY**: `order` `internal/order` `TestAddToCartFlashPriceVariantOnly`

#### Scenario: Advertised price: Sale price at or above the regular price is ignored
- **WHEN** a buyer adds a listing priced 200000 whose active campaign has sale_price 200000, and another whose campaign has sale_price 250000
- **THEN** both cart lines have the regular unit_price
- **VERIFIED BY**: `order` `internal/order` `TestAddToCartFlashPriceNotBelowRegularIgnored`

#### Scenario: Advertised price: No active campaign keeps the regular price
- **WHEN** a buyer adds a listing for which `GetActiveFlashSale` returns active=false
- **THEN** the cart line unit_price equals the regular price
- **VERIFIED BY**: `order` `internal/order` `TestAddToCartNoCampaignRegularPrice`

#### Scenario: Advertised price: Promotion error at add-to-cart falls back to the regular price
- **WHEN** a buyer adds a listing while `GetActiveFlashSale` returns an error
- **THEN** the call succeeds and the cart line unit_price equals the regular price
- **VERIFIED BY**: `order` `internal/order` `TestAddToCartPromotionErrorRegularPrice`

#### Scenario: Advertised price: A cart service without a promotion client is refused
- **WHEN** `order.NewCartService` is called with a nil flash client
- **THEN** it returns a non-nil error naming the flash client and builds no service
- **VERIFIED BY**: `order` `internal/order` `TestNewCartServiceRefusesNilFlashClient`

#### Scenario: Advertised price: Reorder re-prices through add-to-cart
- **WHEN** a buyer reorders a past order whose item was bought at the regular price while a flash campaign with sale_price 350000 is now active
- **THEN** the cart line unit_price is 350000
- **VERIFIED BY**: `order` `internal/order` `TestReorderUsesFlashPrice`

#### Scenario: Advertised price: Flash price is visible end to end after add-to-cart
- **WHEN** a buyer adds a listing with an active campaign (sale_price below the regular price) through the gateway
- **THEN** `GetCart` returns the line unit_price equal to the campaign sale_price
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cart_test.go` `TestAddToCartFlashPriceListingWide`; `contexts/ordering/order/internal/order/flashprice_test.go` `TestCheckoutChargesFlashPrice`

### Requirement: A flash price that cannot be confirmed fails the checkout closed

When `GetActiveFlashSale` returns an error during the checkout pre-check, the line SHALL be decided without the campaign. A line whose cart unit_price is above the regular price SHALL count as a price change (refusal "price changed", re-priced to the regular price). A line whose cart unit_price equals the regular price SHALL proceed at the regular price. A line whose cart unit_price is below the regular price SHALL fail the whole checkout with `UNAVAILABLE`, hold nothing and leave the cart unchanged. When a `ReserveFlashSaleStock` call fails with a transport error, the checkout SHALL fail with `UNAVAILABLE` and release every hold of the attempt.

#### Scenario: Advertised price: Promotion outage blocks a flash-priced line
- **WHEN** a buyer checks out a line whose cart price is below the regular price while `GetActiveFlashSale` returns an error
- **THEN** CreateOrder returns `UNAVAILABLE`, no reservation exists and the cart line unit_price is unchanged
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutPromotionDownFlashLineUnavailable`

#### Scenario: Advertised price: Promotion outage does not block a regular-priced line
- **WHEN** a buyer checks out a line priced at its regular price while `GetActiveFlashSale` returns an error
- **THEN** the order is created at the regular price
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutPromotionDownRegularLineProceeds`

#### Scenario: Advertised price: Cart price above regular is a price change even when promotion is down
- **WHEN** a buyer checks out a line priced above the listing's current regular price while `GetActiveFlashSale` returns an error
- **THEN** CreateOrder returns `FAILED_PRECONDITION` "price changed" and the cart line unit_price equals the regular price
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutPromotionDownCartAboveRegularPriceChanged`

#### Scenario: Advertised price: Hold transport error releases the attempt
- **WHEN** a checkout of two flash-priced lines gets a transport error on the second `ReserveFlashSaleStock`
- **THEN** CreateOrder returns `UNAVAILABLE`, the first flash hold is released, the domain reservations are released and no order exists
- **VERIFIED BY**: `order` `internal/order` `TestCheckoutFlashHoldTransportErrorUnavailable`

#### Scenario: Advertised price: Checkout maps promotion unavailable to UNAVAILABLE
- **WHEN** the service returns `ErrPromotionUnavailable`
- **THEN** the CreateOrder handler returns code `Unavailable`
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateOrderPromotionUnavailableUnavailable`

### Requirement: Checkout refuses more flash units than the buyer may buy

Before anything is held, preview and checkout SHALL add up the selected flash-priced lines of one campaign, variants included. More than `buyer_remaining` SHALL be refused with `FAILED_PRECONDITION`, reason `FLASH_BUYER_LIMIT` and the metadata `allowed`; the cart price SHALL stay. A price change of any line SHALL be reported first. `order` SHALL send the buyer in `ReserveFlashSaleStock`, and a hold refused with `buyer_limit` SHALL end in the same refusal, without `allowed`, with every hold of the attempt released.

#### Scenario: Flash buyer limit: Two variants of one listing are added up
- **WHEN** a buyer who can still buy 2 units checks out 2 units of one variant and 1 of another at the sale price
- **THEN** the checkout is refused with `allowed` 2, no reserve is sent, no saga is left open and the cart prices are unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/order/flash_buyer_limit_test.go` `TestTwoVariantsOfOneListingAreAddedUp`

#### Scenario: Flash buyer limit: A race at the hold ends in the same refusal
- **WHEN** the reserve is refused with `buyer_limit`
- **THEN** the checkout is refused with the same error, the stock is released and the cart price is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/order/flash_buyer_limit_test.go` `TestARaceAtTheHoldEndsInTheSameRefusal`

#### Scenario: Flash buyer limit: The hold names the buyer
- **WHEN** a buyer checks out a flash-priced line
- **THEN** `ReserveFlashSaleStock` carries the id of the buyer
- **VERIFIED BY**: `contexts/ordering/order/internal/order/flash_buyer_limit_test.go` `TestTheHoldNamesTheBuyer`

#### Scenario: Flash buyer limit: The refusal carries the reason and the number
- **WHEN** a checkout is refused because 2 units are allowed
- **THEN** the caller gets `FAILED_PRECONDITION` with reason `FLASH_BUYER_LIMIT`, domain `order` and metadata `allowed` = `2`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/flash_buyer_limit_test.go` `TestTheBuyerLimitRefusalCarriesTheNumber`

#### Scenario: Flash buyer limit: The limit holds from the cart to the cancel
- **WHEN** a sale has limit 2, a buyer tries to order 3 units, then orders 2, then adds the listing again, and then cancels the order
- **THEN** 3 units are refused, 2 are sold at the sale price, the next line has the regular price, and after the cancel the sale price is offered again
- **VERIFIED BY**: `e2e/tests/e2e/features/order/flash_buyer_limit.feature` `Flash buyer limit: The limit holds from the cart to the cancel`

### Requirement: Checkout decides a refused hold by the typed refusal

`order` SHALL decide a refused flash hold by `refusal` and SHALL NOT read `reason`.

#### Scenario: Flash refusal: Checkout reads the refusal and not the text
- **WHEN** the reserve is refused with `refusal` BUYER_LIMIT, or with PRICE_CHANGED and the text `buyer_limit`
- **THEN** the first is refused as the limit per buyer and the second as a changed price
- **VERIFIED BY**: `contexts/ordering/order/internal/order/flash_refusal_test.go` `TestTheHoldRefusalIsDecidedByTheContractValue`
