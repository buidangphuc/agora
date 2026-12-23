## REMOVED Requirements

### Requirement: A user preview is validate-only

**Reason**: it let a service principal take a real hold under a `preview:` id, which left a permanent row per checkout quote.
**Migration**: none. "A preview is validate-only" replaces it; callers keep the same request and response.

## ADDED Requirements

### Requirement: A preview is validate-only

`ValidateAndReserve` from a non-service principal in its own `preview:<id>:` namespace, and from a service principal holding `promotion.reserve` with any `reservation_id` that starts with `preview:`, SHALL run the full validation (active, window, min spend, scope, owner, per-user limit, quota, `new_user_only`) and return the discount, and SHALL write no `voucher_reservations` row, take no lock that writes, and SHALL NOT count toward quota or the per-user limit. For a service principal the request `buyer_id` SHALL be used. `ReleaseReservation` of a preview id SHALL return `released=false` without an error. A preview of a voucher at quota SHALL return `valid=false` with reason `voucher quota exhausted`.

#### Scenario: A buyer preview leaves no trace
- **WHEN** user `buyer-1` calls `ValidateAndReserve` with `preview:buyer-1:SALE10` on a valid quota 1 voucher 5 times
- **THEN** every call returns `valid=true` with the same discount, no row exists in `voucher_reservations`, and a later service reserve on the voucher is valid
- **VERIFIED BY**: team-promotion `internal/rpc` `TestValidateAndReservePreviewWritesNothing`; `team-promotion/internal/rpc/voucher_bind_test.go` `TestValidateAndReservePreviewWritesNothing`

#### Scenario: A preview of an exhausted voucher is refused
- **WHEN** user `buyer-1` previews a voucher whose `used` plus live holds equals quota
- **THEN** the call returns `valid=false` with reason `voucher quota exhausted` and no row is written
- **VERIFIED BY**: unit `team-promotion/internal/voucher` `TestPreviewReportsQuotaExhausted`

#### Scenario: A service preview leaves no trace
- **WHEN** a service principal with `promotion.reserve` calls `ValidateAndReserve` 6 times with `preview:b1:x` on a quota 5 voucher, then releases that id
- **THEN** every call returns `valid=true` with the same discount, no row exists in `voucher_reservations`, and the release returns `released=false`
- **VERIFIED BY**: team-promotion `internal/rpc` `TestValidateAndReserveServicePreviewWritesNothing`

#### Scenario: A buyer cannot preview in another namespace
- **WHEN** user `buyer-1` calls with `preview:buyer-2:x`
- **THEN** the call returns `PermissionDenied`
- **VERIFIED BY**: team-promotion `internal/rpc` `TestValidateAndReservePreviewNamespaceDenied`

### Requirement: Old released and expired holds are purged

team-promotion SHALL delete once a day, and at start, every `voucher_reservations` row that was released more than 30 days ago, and every `reserved` row that is not order-bound and whose `expires_at` is more than 30 days ago. Committed and order-bound holds SHALL be kept.

#### Scenario: Old released and expired unbound holds are purged
- **WHEN** the service starts with holds released 31 and 29 days ago, unbound holds expired 31 and 29 days ago, and an order-bound and a committed hold of 31 days
- **THEN** only the hold released 31 days ago and the unbound hold expired 31 days ago are deleted
- **VERIFIED BY**: team-promotion `internal/app` `TestVoucherReservationPurgeRemovesOldReleasedAndExpired`
