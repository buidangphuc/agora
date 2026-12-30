## MODIFIED Requirements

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
