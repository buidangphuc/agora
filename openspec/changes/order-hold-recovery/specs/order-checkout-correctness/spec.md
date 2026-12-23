## MODIFIED Requirements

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
- **VERIFIED BY**: team-order `internal/order` `TestKeyedRetryRunsWhileAFlashReleaseIsStillOwed`

#### Scenario: Checkout key: A retry runs while a voucher release is still owed

- **WHEN** a keyed checkout fails, its voucher releases fail, and the buyer retries with the same key
- **THEN** the retry places its orders and the failed attempt keeps its recorded voucher holds
- **VERIFIED BY**: team-order `internal/order` `TestKeyedRetryRunsWhileAVoucherReleaseIsStillOwed`, team-order `internal/order` `TestKeyedRetryRunsAfterAStockReleaseUsedUpItsBudget`

#### Scenario: Checkout key: Concurrent retries during a sweep place one order

- **WHEN** six retries with the key of a failed attempt that owes a flash release run at the same time as the reservation sweep
- **THEN** exactly one order exists, and each retry returns it or fails with `aborted`
- **VERIFIED BY**: team-order `internal/order` `TestConcurrentKeyedRetriesAndSweepPlaceOneOrder`

#### Scenario: Checkout key: An unknown placement outcome keeps the key

- **WHEN** placement fails, the order lookup fails too, and the buyer retries with the same key
- **THEN** the retry fails with `aborted` and nothing was released
- **VERIFIED BY**: team-order `internal/order` `TestUnknownPlacementKeepsTheIdempotencyKey`

#### Scenario: Checkout key: An owed release that could not be recorded keeps the key

- **WHEN** a keyed checkout cannot record its flash holds, their release fails, and the buyer retries with the same key
- **THEN** the retry fails with `aborted`
- **VERIFIED BY**: team-order `internal/order` `TestUnrecordedOwedReleaseKeepsTheIdempotencyKey`
