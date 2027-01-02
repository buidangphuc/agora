# order-checkout-correctness Specification

## Purpose
Defines how `order` turns a cart into orders: every order of a checkout or none, each attempt holding its own
stock, a client-supplied idempotency key that makes a retried checkout return the same orders, and a storefront that
sends one key per checkout attempt.

## Requirements

### Requirement: A checkout places all of its orders or none

`order` SHALL reserve and commit the stock of every seller group of a checkout before creating any order, processing
seller groups in a deterministic order, and SHALL then create every order of the checkout and bind each reservation to
its order in a single `order_db` transaction. If any seller group cannot be reserved or committed, or the transaction
fails, the checkout SHALL fail with no order created for any seller, every stock and voucher hold it took released (voucher holds are bound to their pre-assigned order ids before the
transaction, see `order-multishop-checkout`; a bind failure is an ordinary failed step), and the cart unchanged. Compensation SHALL release every reservation of the attempt that holds or may hold stock, including
one still `PENDING` because its local `RESERVED` write failed after `ReserveStock` succeeded. A voucher resolution that
fails after some holds were taken SHALL return those holds, and the hold of the failing call, to compensation so they are
released. If the transaction outcome is ambiguous (an error after a possible commit), `order` SHALL look the
pre-assigned order ids up before compensating: all present → return them as placed; none present → compensate; anything
else → fail with `INTERNAL` without releasing stock. An insufficient-stock refusal SHALL fail with `RESOURCE_EXHAUSTED`,
and a commit refused because the reservation was already released SHALL fail with `FAILED_PRECONDITION`.

#### Scenario: One seller out of stock fails the whole two-seller checkout

- **WHEN** a buyer checks out a cart with one item from seller A (stock available) and one item from seller B whose
  quantity exceeds B's stock
- **THEN** the call fails with `resource_exhausted`, the buyer has no new order from either seller, seller A's listing
  stock is back to its value before the checkout, and the cart still holds both items
- **VERIFIED BY**: e2e `features/order/oic_checkout_correctness.feature` "One seller out of stock fails the whole two-seller checkout"

#### Scenario: A two-seller checkout places one order per seller

- **WHEN** a buyer checks out a cart with in-stock items from two sellers
- **THEN** exactly two `Pending` orders are returned, one per seller, each listing's stock is reduced by its quantity, and
  the checked-out items are removed from the cart
- **VERIFIED BY**: `contexts/ordering/order/internal/order/multiseller_test.go` `TestCheckout_TwoSellers_OneOrderEach`; `contexts/catalog/listing/internal/store/pg_reservation_test.go` `TestPG_CommitReservation_Outcomes`

#### Scenario: Fulfilment: A reservation left PENDING is released by compensation
- **WHEN** `ReserveStock` succeeds for a seller group but the local write of its status `RESERVED` fails, and the checkout then fails
- **THEN** compensation calls `ReleaseStock` for that reservation id and the saga is marked compensated
- **VERIFIED BY**: `order` `internal/order` `TestCompensationReleasesPendingReservation`

#### Scenario: Fulfilment: Holds taken before a voucher resolution error are released
- **WHEN** a checkout with a shop voucher and a platform voucher fails because the promotion service errors on the platform voucher after the shop hold was taken
- **THEN** the call fails with the promotion-unavailable error and `ReleaseReservation` was called for the shop hold id and for the platform hold id
- **VERIFIED BY**: `order` `internal/order` `TestCreateOrders_CompensationReleasesVoucher`

#### Scenario: Fulfilment: A reservation already released in domain is a no-op in compensation
- **WHEN** compensation releases a `PENDING` reservation for which `listing` has no record
- **THEN** the release succeeds, the reservation is marked released and no error is logged as a failure
- **VERIFIED BY**: `order` `internal/order` `TestCompensationPendingUnknownToDomainIsNoop`

### Requirement: Every checkout attempt holds its own reservations

`order` SHALL derive each reservation id from the checkout attempt (its saga) and the cart item, so two attempts
never share a reservation and an attempt that follows a compensated one reserves stock normally instead of hitting a
released reservation. The idempotency key SHALL NOT be part of the reservation id. A checkout attempt left in progress
past the reservation TTL (crash) SHALL be settled by the `order` sweep: its held reservations released, the attempt
marked compensated and its idempotency key freed. The reservation sweep SHALL also release a reservation that is still
`PENDING` past its `expires_at`, together with `RESERVED` and `RELEASE_FAILED` ones.

#### Scenario: An unkeyed retry after a failed checkout succeeds

- **WHEN** a buyer's two-seller checkout without an `Idempotency-Key` fails because seller B is out of stock, seller B
  restocks the listing, and the buyer checks out the same cart again without a key
- **THEN** the second checkout returns one order per seller and seller A's listing stock is reduced by its quantity once
- **VERIFIED BY**: `contexts/ordering/order/internal/order/reservation_id_test.go` `TestUnkeyedRetryAfterCompensationReservesAgainAndDecrementsOnce`

#### Scenario: Fulfilment: The sweep releases a PENDING reservation past its expiry
- **WHEN** a reservation is `PENDING` with `expires_at` before now and the reservation sweep runs
- **THEN** `ReleaseStock` is called once for its id, its status is `RELEASED`, and a second sweep makes no call
- **VERIFIED BY**: `order` `internal/order` `TestSweepReleasesExpiredPendingReservation`

#### Scenario: Fulfilment: The sweep leaves a PENDING reservation that has not expired
- **WHEN** a reservation is `PENDING` with `expires_at` after now and the reservation sweep runs
- **THEN** no `ReleaseStock` call is made and its status is still `PENDING`
- **VERIFIED BY**: `order` `internal/store` `TestFindReleasableExcludesUnexpiredPending_Postgres`

#### Scenario: Fulfilment: The sweep never releases a COMMITTED reservation of a live order
- **WHEN** a reservation is `COMMITTED` and its order is not cancelled and the reservation sweep runs after its `expires_at`
- **THEN** no `ReleaseStock` call is made for it
- **VERIFIED BY**: `order` `internal/store` `TestFindReleasableExcludesCommitted_Postgres`

### Requirement: Checkout is idempotent on the client's idempotency key

`CreateOrder` SHALL read the `idempotency-key` request metadata forwarded by the gateway (rejecting a value that is not
1–255 printable ASCII bytes with `INVALID_ARGUMENT` before reserving anything). For one buyer, the first request with a
key SHALL run the checkout; a later request with the same key SHALL return the orders of the first request without
reserving stock, creating an order or touching the voucher again, and SHALL re-attempt the cart clear. A request whose
first attempt is still running SHALL fail with `ABORTED` (retryable). A key whose checkout failed and was compensated
SHALL be reusable for a fresh checkout, also while a voucher or flash release of the failed attempt is still owed, as
long as every owed hold is recorded on that attempt; the sweep SHALL still settle those releases, and SHALL NOT touch
the new attempt. A checkout whose placement outcome is unknown SHALL keep its key, and so SHALL an attempt that owes a
release it could not record. Keys SHALL be scoped to the buyer. A request without a key SHALL run a fresh
checkout every time.

#### Scenario: The same idempotency key returns the same orders

- **WHEN** a buyer calls `CreateOrder` twice with the same `Idempotency-Key` for a cart with quantity 2 of a listing with
  stock 10
- **THEN** both calls return the same order ids, the buyer has exactly one new order, and the listing's stock is 8
- **VERIFIED BY**: `contexts/ordering/order/internal/order/idempotent_checkout_test.go` `TestKeyedCheckout_SameKeyReturnsSameOrders`

#### Scenario: Concurrent checkouts with one key create one set of orders

- **WHEN** a buyer sends two `CreateOrder` calls with the same `Idempotency-Key` at the same time
- **THEN** each call either returns the same order ids or fails with `aborted`, at least one returns orders, and exactly
  one order exists with its stock reduced once
- **VERIFIED BY**: `contexts/ordering/order/internal/order/idempotent_checkout_test.go` `TestKeyedCheckout_ConcurrentDuplicatesCreateOneOrderSet`, `contexts/ordering/order/internal/store/saga_idempotency_pg_test.go` `TestSagaIdempotencyKey_Postgres`

#### Scenario: A failed checkout frees its idempotency key

- **WHEN** a buyer's checkout with key K fails because an item is out of stock, the seller restocks it, and the buyer
  checks out with key K again
- **THEN** the second call creates the order
- **VERIFIED BY**: `contexts/ordering/order/internal/order/idempotent_checkout_test.go` `TestKeyedCheckout_FailedCheckoutFreesTheKey`, `contexts/ordering/order/internal/store/saga_idempotency_pg_test.go` `TestSagaIdempotencyKey_Postgres`

#### Scenario: Idempotency keys are scoped to the buyer

- **WHEN** two different buyers each check out with the same `Idempotency-Key` value
- **THEN** each buyer receives their own new order
- **VERIFIED BY**: `contexts/ordering/order/internal/order/idempotent_checkout_test.go` `TestKeyedCheckout_KeysAreScopedToTheBuyer`, `contexts/ordering/order/internal/store/saga_idempotency_pg_test.go` `TestSagaIdempotencyKey_Postgres`

#### Scenario: Checkout key: A retry runs while a flash release is still owed

- **WHEN** a keyed checkout fails after its flash holds were taken, one flash release fails, and the buyer retries with the same key
- **THEN** the retry places its order, the failed attempt stays PENDING with the owed hold recorded, and a later sweep releases that hold and none of the new order
- **VERIFIED BY**: `order` `internal/order` `TestKeyedRetryRunsWhileAFlashReleaseIsStillOwed`

#### Scenario: Checkout key: A retry runs while a voucher release is still owed

- **WHEN** a keyed checkout fails, its voucher releases fail, and the buyer retries with the same key
- **THEN** the retry places its orders and the failed attempt keeps its recorded voucher holds
- **VERIFIED BY**: `order` `internal/order` `TestKeyedRetryRunsWhileAVoucherReleaseIsStillOwed`, `order` `internal/order` `TestKeyedRetryRunsAfterAStockReleaseUsedUpItsBudget`

#### Scenario: Checkout key: Concurrent retries during a sweep place one order

- **WHEN** six retries with the key of a failed attempt that owes a flash release run at the same time as the reservation sweep
- **THEN** exactly one order exists, and each retry returns it or fails with `aborted`
- **VERIFIED BY**: `order` `internal/order` `TestConcurrentKeyedRetriesAndSweepPlaceOneOrder`

#### Scenario: Checkout key: An unknown placement outcome keeps the key

- **WHEN** placement fails, the order lookup fails too, and the buyer retries with the same key
- **THEN** the retry fails with `aborted` and nothing was released
- **VERIFIED BY**: `order` `internal/order` `TestUnknownPlacementKeepsTheIdempotencyKey`

#### Scenario: Checkout key: An owed release that could not be recorded keeps the key

- **WHEN** a keyed checkout cannot record its flash holds, their release fails, and the buyer retries with the same key
- **THEN** the retry fails with `aborted`
- **VERIFIED BY**: `order` `internal/order` `TestUnrecordedOwedReleaseKeepsTheIdempotencyKey`

### Requirement: The storefront sends one idempotency key per checkout attempt

`buyer` SHALL generate a fresh random key for each checkout attempt, send it as the `Idempotency-Key` header on
the gateway `CreateOrder` call, and reuse it for every resubmission of the same attempt (double click, retry after an
error or a timeout, a replayed submission). It SHALL start a new key once a checkout succeeds or when the submitted
address, payment method, voucher or items change. An `aborted` answer SHALL be shown as a checkout still in progress that
the buyer can retry.

#### Scenario: A replayed checkout submission creates no second order

- **WHEN** a buyer places an order on the checkout page and the same checkout submission is sent a second time
- **THEN** the buyer has exactly one new order and the listing's stock is reduced once
- **VERIFIED BY**: `apps/buyer/src/features/order/PlaceOrderForm.test.tsx` `two submits of one attempt send the same key`; `apps/buyer/src/features/order/actions.test.ts` `Checkout coherence: only valid vouchers are placed - scoped vouchers, items and confirmed address reach createOrder and no legacy voucher is sent`; `apps/buyer/src/lib/gateway/orders.test.ts` `createOrder sends the Idempotency-Key call header when a key is given`; `contexts/ordering/order/internal/order/idempotent_checkout_test.go` `TestKeyedCheckout_ConcurrentDuplicatesCreateOneOrderSet`; `edge/gateway/internal/edge/headers_test.go` `TestIdempotencyKeyForwardedAndValidated`; `contexts/ordering/order/internal/rpc/checkout_ownership_replay_test.go` `TestCreateOrder_ReplayWithRefilledCartReturnsFirstOrders`; `contexts/ordering/order/internal/store/saga_idempotency_pg_test.go` `TestSagaIdempotencyKey_Postgres`

#### Scenario: A new checkout after a completed one creates a new order

- **WHEN** a buyer completes a checkout, adds the listing to the cart again and places a second order from the checkout
  page
- **THEN** the buyer has two distinct new orders
- **VERIFIED BY**: `apps/buyer/src/features/order/PlaceOrderForm.test.tsx` `a new attempt after a success sends a new key`; `contexts/ordering/order/internal/rpc/checkout_ownership_replay_test.go` `TestCreateOrder_NewKeyPlacesANewOrder`

### Requirement: Only a user can place an order

`CreateOrder` SHALL require a USER principal. A SERVICE principal or any other non-user principal SHALL get
`PERMISSION_DENIED`, whatever its scopes, and SHALL NOT reserve stock or create an order. No service places orders on a
buyer's behalf.

#### Scenario: A service token cannot place an order

- **WHEN** a client calls `CreateOrder` through the gateway with a validly signed SERVICE token for a cart line of a
  listing with stock 5
- **THEN** the call fails with `permission_denied`, no order is created, and the listing's stock is still 5
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_test.go` `TestOrderHandler_CreateOrder_UserOnly`

### Requirement: A voucher code is stored in one form

`order` SHALL store and send a voucher code trimmed and in upper case, and SHALL compare codes in that form.

#### Scenario: A code typed in lower case
- **WHEN** a buyer orders with ` save10 `
- **THEN** the order and its events carry `SAVE10`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/voucher_code_test.go` `TestAVoucherCodeIsStoredUpperCaseAndTrimmed`

#### Scenario: One code in two spellings
- **WHEN** a checkout names `save10` and `SAVE10`
- **THEN** it is refused with `VOUCHER_CODE_REPEATED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/voucher_code_test.go` `TestACodeInTwoSpellingsIsARepeat`

### Requirement: A listing with variants is added with a variant

`AddToCart` SHALL refuse a listing that has variants when no variant is named, with a reason.

#### Scenario: No variant named
- **WHEN** a buyer adds a listing with variants without a variant
- **THEN** the call is refused with a reason and the cart is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cart_input_test.go` `TestAListingWithVariantsNeedsAVariant`

### Requirement: Checkout and reorder never take a line without its variant

Preview and checkout SHALL refuse, before anything is held, a selected line of a listing with variants that names none (`VARIANT_REQUIRED`) or one that the listing does not have (`VARIANT_UNKNOWN`), with `listing_id` and `cart_item_id` in the metadata. When the same call has just dropped a bundle tag, preview and checkout SHALL answer the price change first. A reorder SHALL check all lines before it writes the first, and its refusal SHALL name the `listing_id`.

#### Scenario: A cart line without its variant
- **WHEN** a selected cart line names no variant, or one that is gone, of a listing with variants
- **THEN** preview and checkout are refused with the line named and nothing is reserved
- **VERIFIED BY**: `contexts/ordering/order/internal/order/checkout_variant_test.go` `TestACartLineWithoutItsVariantIsNotSold`

#### Scenario: A dropped bundle is told before a missing variant
- **WHEN** a listing of a bundle in the cart has gained variants and the buyer checks out
- **THEN** the bundle tag is dropped and the answer is the price change, not the missing variant
- **VERIFIED BY**: `contexts/ordering/order/internal/order/bundle_checkout_unit_test.go` `TestADroppedBundleIsToldBeforeAMissingVariant`

#### Scenario: A reorder with a refused line
- **WHEN** the second line of a past order can no longer be added
- **THEN** the reorder is refused with its listing and the cart does not change
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cart_test.go` `TestAReorderWithARefusedLineAddsNothing`
