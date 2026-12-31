# voucher-reservation-integrity Specification

## Purpose
Defines how `promotion` holds, binds, commits and releases voucher reservations so that quota is never exceeded and a preview writes nothing.

## Requirements

### Requirement: Voucher quota is enforced at reserve against used plus live holds

`ValidateAndReserve` for a voucher with `quota > 0` SHALL take the per-voucher lock (a transaction-scoped `pg_advisory_xact_lock` keyed on the voucher id, taken before any count) and SHALL refuse with `valid=false` and refusal `VOUCHER_REFUSAL_QUOTA_EXHAUSTED` when `used` plus the number of live holds of that voucher is at least `quota`. A hold is live when its status is `reserved` and it is either order-bound or has `expires_at` after now. The per-user limit and the quota SHALL both count: committed uses (`used`), live unbound holds, and order-bound holds. The read of `used`, the counts and the hold insert SHALL happen inside the lock in one transaction. `quota = 0` SHALL stay unlimited and SHALL take no quota lock. A released hold and an unbound hold past its `expires_at` SHALL stop counting.

#### Scenario: Parallel reserves cannot exceed the quota
- **WHEN** 20 concurrent `ValidateAndReserve` calls with distinct reservation ids and distinct buyers run on a voucher with quota 5 and used 0
- **THEN** exactly 5 are valid, 15 return `valid=false` with refusal `VOUCHER_REFUSAL_QUOTA_EXHAUSTED`, and `used` is still 0 until commits arrive
- **VERIFIED BY**: Postgres `contexts/growth/promotion/internal/voucher/voucher_concurrency_test.go` `TestQuotaRaceAtReserve`

#### Scenario: Live holds count toward the quota
- **WHEN** a voucher with quota 2 and used 1 has one live unbound hold and another buyer reserves
- **THEN** the call returns `valid=false` with refusal `VOUCHER_REFUSAL_QUOTA_EXHAUSTED`; after the hold is released, the same call is valid
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher` `TestQuotaExhaustedRejected`, `TestQuotaCountsLiveHolds`

#### Scenario: An expired unbound hold frees quota and an order-bound hold does not
- **WHEN** a voucher with quota 1 has a hold whose `expires_at` has passed, and a second voucher with quota 1 has an order-bound hold past the same age
- **THEN** a reserve on the first voucher is valid and a reserve on the second returns `valid=false` with refusal `VOUCHER_REFUSAL_QUOTA_EXHAUSTED`
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher` `TestExpiredHoldFreesQuota`, `TestBoundHoldKeepsQuota`

#### Scenario: Quota zero is unlimited
- **WHEN** a voucher with quota 0 receives 50 reserves from distinct buyers
- **THEN** all 50 are valid and no quota lock is taken
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher` `TestZeroQuotaUnlimited`

#### Scenario: Idempotent replay is not re-counted
- **WHEN** a reservation id that already holds a voucher is replayed while the voucher is at quota
- **THEN** the replay returns the original result and the live-hold count is unchanged
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher` `TestValidateAndReserveIdempotent`

### Requirement: BindReservation makes a hold order-bound

`VoucherService.BindReservation(reservation_id, order_id)` SHALL require a SERVICE principal holding `promotion.reserve`. For a `reserved` hold that is not past `expires_at` (or is already bound), it SHALL store `order_id` and `bound_at` and return `bound=true`. A hold that is `reserved` and unbound with `expires_at` in the past SHALL be refused with `FAILED_PRECONDITION`. An unknown `reservation_id` SHALL return `NOT_FOUND`; an empty `reservation_id` or `order_id` SHALL return `INVALID_ARGUMENT`; a released hold SHALL return `FAILED_PRECONDITION`. A repeated bind with the same `order_id` SHALL return `bound=true` without change; a bind with a different `order_id` on a bound hold SHALL return `FAILED_PRECONDITION`. The bind SHALL NOT look the order up and SHALL NOT require the order to exist, because the order service binds before it writes the order row (with its pre-generated order id). The bind SHALL be one conditional update inside the per-voucher lock, so it cannot race with the expiry boundary of a concurrent reserve count. A committed hold bound to the same `order_id` SHALL return `bound=true` unchanged.

#### Scenario: Binding a live hold
- **WHEN** the order service binds a reserved hold with 1 s left before `expires_at`
- **THEN** the call returns `bound=true` and the stored hold has that `order_id` and a non-null `bound_at`
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher` `TestBindReservationBindsLiveHold`

#### Scenario: Binding is idempotent
- **WHEN** the same `BindReservation(r1, o1)` is sent twice
- **THEN** both return `bound=true` and the hold is unchanged after the second
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher` `TestBindReservationIdempotent`

#### Scenario: A hold already expired at bind time is refused
- **WHEN** `BindReservation` is called for an unbound hold at or after its `expires_at`
- **THEN** the call returns `FAILED_PRECONDITION` and the hold stays unbound
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher` `TestBindReservationRefusesExpiredHold`

#### Scenario: Unknown, released and conflicting binds are refused
- **WHEN** `BindReservation` is called for an unknown id, for a released hold, for a hold bound to another order, and with an empty `order_id`
- **THEN** the calls return `NOT_FOUND`, `FAILED_PRECONDITION`, `FAILED_PRECONDITION` and `INVALID_ARGUMENT` and no row changes
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/rpc/voucher_bind_test.go` `TestBindReservationErrors`

#### Scenario: Binding needs no order row
- **WHEN** `BindReservation(r1, o-new)` is called while no order `o-new` exists anywhere
- **THEN** the call returns `bound=true` and no other service is called
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher` `TestBindReservationDoesNotNeedOrder`

#### Scenario: A committed hold bound to the same order returns bound
- **WHEN** a hold bound to `o1` is committed and `BindReservation(r1, o1)` is sent again, then `BindReservation(r1, o2)`
- **THEN** the first returns `bound=true`, the second `FAILED_PRECONDITION`
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher` `TestBindReservationCommittedSameOrder`

#### Scenario: A non-service caller cannot bind
- **WHEN** a user principal calls `BindReservation`
- **THEN** the call returns `PermissionDenied`
- **VERIFIED BY**: `promotion` `internal/rpc` `TestBindReservationRequiresServicePrincipal`

### Requirement: Order-bound holds do not expire by time

An order-bound hold SHALL NOT expire by time and SHALL count toward the quota and the per-user limit until it is committed or released. An unbound hold SHALL keep the `VOUCHER_RESERVATION_TTL` expiry (default 15 minutes). `CommitReservation` SHALL accept an order-bound hold regardless of its age; it SHALL refuse (`committed=false`) an unbound hold whose `expires_at` has passed. `ReleaseReservation` SHALL release a hold in either state.

#### Scenario: A bound hold commits long after its TTL
- **WHEN** a hold is bound, the clock advances 24 h past `expires_at`, and `CommitReservation` is called
- **THEN** it returns `committed=true` and `used` increases by 1
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher` `TestCommitAcceptsBoundHoldPastExpiry`

#### Scenario: An unbound expired hold cannot be committed
- **WHEN** an unbound hold is past `expires_at` and `CommitReservation` is called
- **THEN** it returns `committed=false`, the hold stays `reserved` and `used` is unchanged
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher` `TestCommitRefusesExpiredUnboundHold`

#### Scenario: A bound hold can be released and then frees its quota
- **WHEN** a bound, uncommitted hold on a quota 1, `per_user_limit` 1 voucher is released and the same buyer reserves again
- **THEN** release returns `released=true`, the hold is `released`, and the reserve is valid (quota and per-user count freed)
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher` `TestReleaseFreesBoundHoldQuota`

### Requirement: A preview is validate-only

`ValidateAndReserve` from a non-service principal in its own `preview:<id>:` namespace, and from a service principal holding `promotion.reserve` with any `reservation_id` that starts with `preview:`, SHALL run the full validation (active, window, min spend, scope, owner, per-user limit, quota, `new_user_only`) and return the discount, and SHALL write no `voucher_reservations` row, take no lock that writes, and SHALL NOT count toward quota or the per-user limit. For a service principal the request `buyer_id` SHALL be used. `ReleaseReservation` of a preview id SHALL return `released=false` without an error. A preview of a voucher at quota SHALL return `valid=false` with refusal `VOUCHER_REFUSAL_QUOTA_EXHAUSTED`.

#### Scenario: A buyer preview leaves no trace
- **WHEN** user `buyer-1` calls `ValidateAndReserve` with `preview:buyer-1:SALE10` on a valid quota 1 voucher 5 times
- **THEN** every call returns `valid=true` with the same discount, no row exists in `voucher_reservations`, and a later service reserve on the voucher is valid
- **VERIFIED BY**: `promotion` `internal/rpc` `TestValidateAndReservePreviewWritesNothing`; `contexts/growth/promotion/internal/rpc/voucher_bind_test.go` `TestValidateAndReservePreviewWritesNothing`

#### Scenario: A preview of an exhausted voucher is refused
- **WHEN** user `buyer-1` previews a voucher whose `used` plus live holds equals quota
- **THEN** the call returns `valid=false` with refusal `VOUCHER_REFUSAL_QUOTA_EXHAUSTED` and no row is written
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher` `TestPreviewReportsQuotaExhausted`

#### Scenario: A service preview leaves no trace
- **WHEN** a service principal with `promotion.reserve` calls `ValidateAndReserve` 6 times with `preview:b1:x` on a quota 5 voucher, then releases that id
- **THEN** every call returns `valid=true` with the same discount, no row exists in `voucher_reservations`, and the release returns `released=false`
- **VERIFIED BY**: `promotion` `internal/rpc` `TestValidateAndReserveServicePreviewWritesNothing`

#### Scenario: A buyer cannot preview in another namespace
- **WHEN** user `buyer-1` calls with `preview:buyer-2:x`
- **THEN** the call returns `PermissionDenied`
- **VERIFIED BY**: `promotion` `internal/rpc` `TestValidateAndReservePreviewNamespaceDenied`

### Requirement: Old released and expired holds are purged

`promotion` SHALL delete once a day, and at start, every `voucher_reservations` row that was released more than 30 days ago, and every `reserved` row that is not order-bound and whose `expires_at` is more than 30 days ago. Committed and order-bound holds SHALL be kept.

#### Scenario: Old released and expired unbound holds are purged
- **WHEN** the service starts with holds released 31 and 29 days ago, unbound holds expired 31 and 29 days ago, and an order-bound and a committed hold of 31 days
- **THEN** only the hold released 31 days ago and the unbound hold expired 31 days ago are deleted
- **VERIFIED BY**: `promotion` `internal/app` `TestVoucherReservationPurgeRemovesOldReleasedAndExpired`

### Requirement: The deletion of a voucher never loses a reservation

The foreign key of `voucher_reservations.voucher_id` SHALL be `ON DELETE RESTRICT`. A deletion SHALL lock the voucher row before it looks for reservations, and a new reservation SHALL lock the same row before it is stored. A reservation that comes after an archive SHALL be refused as `VOUCHER_REFUSAL_INACTIVE`, and one that comes after a deletion as `VOUCHER_REFUSAL_CODE_NOT_FOUND`.

#### Scenario: Voucher delete: A used voucher cannot be removed from the table
- **WHEN** a statement deletes a voucher row that a reservation points to
- **THEN** the database refuses it and the reservation stays
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/voucher_delete_pg_test.go` `TestAReservationKeepsItsVoucherRow`

#### Scenario: Voucher delete: The archive keeps the reservations and drops the saves
- **WHEN** a voucher with a committed and a released reservation and two saves is deleted through the store
- **THEN** it has `archived_at`, both reservations are unchanged, and the saves are gone
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/voucher_delete_pg_test.go` `TestTheArchiveKeepsReservationsAndDropsSaves`

#### Scenario: Voucher delete: A reservation and a deletion at the same time
- **WHEN** a reservation and a deletion of the same voucher run at the same time, many times, for a voucher with and without a quota
- **THEN** each time either the reservation is stored and the voucher is archived, or the voucher is gone and the reservation is refused
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/voucher_delete_pg_test.go` `TestAReservationAndADeletionNeverMissEachOther`

#### Scenario: Voucher delete: A late reservation is a refusal, not an error
- **WHEN** the voucher is archived or removed between the check of a reservation and its insert
- **THEN** the caller gets `valid` false with `INACTIVE` or `CODE_NOT_FOUND`
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_delete_test.go` `TestAReservationThatLosesTheRaceIsRefused`

### Requirement: A release undoes a commit, and each is one transaction

`CommitReservation` and `ReleaseReservation` SHALL each run in one database transaction. Commit SHALL run `UPDATE voucher_reservations SET status = 'committed' WHERE reservation_id = $1 AND status = 'reserved'` returning the voucher id, and SHALL increment `vouchers.used` by 1 in the same transaction only when that update changed a row. Release SHALL lock the hold, set it to `released` whether it was reserved or committed, and SHALL lower `vouchers.used` by 1 in the same transaction only when it was committed. Release SHALL NOT read the end date or the state of the voucher: a voucher that comes back keeps its own end date. A commit of an already committed hold SHALL return `committed=true` with no second increment; a commit of a released or unknown hold SHALL return `committed=false`; a release of an already released hold SHALL return `released=true` and change nothing; a release of an unknown id SHALL return `released=false`. Whatever the order of a commit and a release of one hold, it SHALL end `released` with the `used` of before. `used` SHALL never be below 0.

#### Scenario: Concurrent commits increment once
- **WHEN** 10 `CommitReservation` calls for the same reserved hold run concurrently
- **THEN** all 10 return `committed=true` and `used` is exactly 1
- **VERIFIED BY**: Postgres `contexts/growth/promotion/internal/voucher/voucher_concurrency_test.go` `TestConcurrentCommitIncrementsOnce`; unit `contexts/growth/promotion/internal/voucher` `TestCommitIdempotentAndRelease`

#### Scenario: Commit racing release has one winner
- **WHEN** `CommitReservation` and `ReleaseReservation` run concurrently for one reserved hold, repeated 50 times
- **THEN** in every run the release returns `released=true`, the final status is `released` and `used` is 0, whether the commit returned true or false
- **VERIFIED BY**: Postgres `contexts/growth/promotion/internal/voucher/voucher_concurrency_test.go` `TestCommitReleaseRaceHasOneWinner`

#### Scenario: A failed increment rolls the commit back
- **WHEN** the `used` increment fails inside `CommitReservation`
- **THEN** the call returns an error and the hold is still `reserved`
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher` `TestCommitRollsBackWhenIncrementFails`

#### Scenario: Release of a committed hold gives its use back
- **WHEN** `ReleaseReservation` is called twice for the committed hold of a voucher with a quota of 1 and a limit of 1 per buyer
- **THEN** both return `released=true`, `used` falls once from 1 to 0, and the same buyer can reserve the voucher again
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher/voucher_test.go` `TestReleaseGivesACommittedUseBack`; Postgres `contexts/growth/promotion/internal/voucher/voucher_concurrency_test.go` `TestReleasesAtOnceGiveOneUseBack`

#### Scenario: A voucher that comes back can be of no use
- **WHEN** the committed hold of a voucher that has ended, was stopped or was archived is released
- **THEN** the release returns `released=true` with the use back, and a new reservation of the voucher is refused as before
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher/voucher_test.go` `TestAReturnedVoucherKeepsItsEndDate`

#### Scenario: A failed count rolls the release back
- **WHEN** the change of `used` fails inside `ReleaseReservation` of a committed hold
- **THEN** the call returns an error, and the hold is still `committed`
- **VERIFIED BY**: Postgres `contexts/growth/promotion/internal/voucher/voucher_concurrency_test.go` `TestAFailedReleaseLeavesTheHoldCommitted`

#### Scenario: Commit of a released or unknown hold is refused
- **WHEN** `CommitReservation` is called for a released hold and for an id that never existed
- **THEN** both return `committed=false` and `used` is unchanged
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher` `TestCommitIdempotentAndRelease`
