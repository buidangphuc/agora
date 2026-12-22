## MODIFIED Requirements

### Requirement: A checkout places all of its orders or none

`team-order` SHALL reserve and commit the stock of every seller group of a checkout before creating any order, processing
seller groups in a deterministic order, and SHALL then create every order of the checkout and bind each reservation to
its order in a single `order_db` transaction. If any seller group cannot be reserved or committed, or the transaction
fails, the checkout SHALL fail with no order created for any seller, every stock and voucher hold it took released (voucher holds are bound to their pre-assigned order ids before the
transaction, see `order-multishop-checkout`; a bind failure is an ordinary failed step), and the cart unchanged. Compensation SHALL release every reservation of the attempt that holds or may hold stock, including
one still `PENDING` because its local `RESERVED` write failed after `ReserveStock` succeeded. A voucher resolution that
fails after some holds were taken SHALL return those holds, and the hold of the failing call, to compensation so they are
released. If the transaction outcome is ambiguous (an error after a possible commit), `team-order` SHALL look the
pre-assigned order ids up before compensating: all present → return them as placed; none present → compensate; anything
else → fail with `INTERNAL` without releasing stock. An insufficient-stock refusal SHALL fail with `RESOURCE_EXHAUSTED`,
and a commit refused because the reservation was already released SHALL fail with `FAILED_PRECONDITION`.

#### Scenario: One seller out of stock fails the whole two-seller checkout

- **WHEN** a buyer checks out a cart with one item from seller A (stock available) and one item from seller B whose
  quantity exceeds B's stock
- **THEN** the call fails with `resource_exhausted`, the buyer has no new order from either seller, seller A's listing
  stock is back to its value before the checkout, and the cart still holds both items
- **VERIFIED BY**: platform-e2e `features/order/oic_checkout_correctness.feature` "One seller out of stock fails the whole two-seller checkout"

#### Scenario: A two-seller checkout places one order per seller

- **WHEN** a buyer checks out a cart with in-stock items from two sellers
- **THEN** exactly two `Pending` orders are returned, one per seller, each listing's stock is reduced by its quantity, and
  the checked-out items are removed from the cart
- **VERIFIED BY**: platform-e2e `features/order/oic_checkout_correctness.feature` "A two-seller checkout places one order per seller"

#### Scenario: Fulfilment: A reservation left PENDING is released by compensation
- **WHEN** `ReserveStock` succeeds for a seller group but the local write of its status `RESERVED` fails, and the checkout then fails
- **THEN** compensation calls `ReleaseStock` for that reservation id and the saga is marked compensated
- **VERIFIED BY**: team-order `internal/order` `TestCompensationReleasesPendingReservation`

#### Scenario: Fulfilment: Holds taken before a voucher resolution error are released
- **WHEN** a checkout with a shop voucher and a platform voucher fails because the promotion service errors on the platform voucher after the shop hold was taken
- **THEN** the call fails with the promotion-unavailable error and `ReleaseReservation` was called for the shop hold id and for the platform hold id
- **VERIFIED BY**: team-order `internal/order` `TestCreateOrders_CompensationReleasesVoucher`

#### Scenario: Fulfilment: A reservation already released in domain is a no-op in compensation
- **WHEN** compensation releases a `PENDING` reservation for which `team-domain` has no record
- **THEN** the release succeeds, the reservation is marked released and no error is logged as a failure
- **VERIFIED BY**: team-order `internal/order` `TestCompensationPendingUnknownToDomainIsNoop`

### Requirement: Every checkout attempt holds its own reservations

`team-order` SHALL derive each reservation id from the checkout attempt (its saga) and the cart item, so two attempts
never share a reservation and an attempt that follows a compensated one reserves stock normally instead of hitting a
released reservation. The idempotency key SHALL NOT be part of the reservation id. A checkout attempt left in progress
past the reservation TTL (crash) SHALL be settled by the `team-order` sweep: its held reservations released, the attempt
marked compensated and its idempotency key freed. The reservation sweep SHALL also release a reservation that is still
`PENDING` past its `expires_at`, together with `RESERVED` and `RELEASE_FAILED` ones.

#### Scenario: An unkeyed retry after a failed checkout succeeds

- **WHEN** a buyer's two-seller checkout without an `Idempotency-Key` fails because seller B is out of stock, seller B
  restocks the listing, and the buyer checks out the same cart again without a key
- **THEN** the second checkout returns one order per seller and seller A's listing stock is reduced by its quantity once
- **VERIFIED BY**: `team-order/internal/order/reservation_id_test.go` `TestUnkeyedRetryAfterCompensationReservesAgainAndDecrementsOnce`

#### Scenario: Fulfilment: The sweep releases a PENDING reservation past its expiry
- **WHEN** a reservation is `PENDING` with `expires_at` before now and the reservation sweep runs
- **THEN** `ReleaseStock` is called once for its id, its status is `RELEASED`, and a second sweep makes no call
- **VERIFIED BY**: team-order `internal/order` `TestSweepReleasesExpiredPendingReservation`

#### Scenario: Fulfilment: The sweep leaves a PENDING reservation that has not expired
- **WHEN** a reservation is `PENDING` with `expires_at` after now and the reservation sweep runs
- **THEN** no `ReleaseStock` call is made and its status is still `PENDING`
- **VERIFIED BY**: team-order `internal/store` `TestFindReleasableExcludesUnexpiredPending_Postgres`

#### Scenario: Fulfilment: The sweep never releases a COMMITTED reservation of a live order
- **WHEN** a reservation is `COMMITTED` and its order is not cancelled and the reservation sweep runs after its `expires_at`
- **THEN** no `ReleaseStock` call is made for it
- **VERIFIED BY**: team-order `internal/store` `TestFindReleasableExcludesCommitted_Postgres`
