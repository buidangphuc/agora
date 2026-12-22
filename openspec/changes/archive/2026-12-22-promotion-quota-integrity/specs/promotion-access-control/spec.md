## MODIFIED Requirements

### Requirement: Voucher saga RPCs are service-only

`CommitReservation`, `ReleaseReservation` and `BindReservation` SHALL require a SERVICE principal holding `promotion.reserve`.
`ValidateAndReserve` from such a service SHALL be trusted as-is. From any other authenticated caller it SHALL be a
preview, and a preview SHALL be validate-only (it runs the validation and returns the discount but writes no reservation row and counts toward no quota or per-user limit): `buyer_id` SHALL be forced to the caller's own id, and `reservation_id` SHALL start with `preview:<caller
id>:`, otherwise the call SHALL fail with `permission_denied`. An anonymous caller SHALL receive `unauthenticated`.

#### Scenario: A buyer previews a voucher under their own namespace

- **WHEN** a logged-in buyer calls `ValidateAndReserve` through the gateway with `reservation_id` `preview:<own id>:<code>`
- **THEN** the call succeeds, the discount is computed for that buyer and no `voucher_reservations` row exists for that id
- **VERIFIED BY**: team-promotion `internal/rpc` `TestValidateAndReservePreviewWritesNothing`; `team-promotion/internal/rpc/voucher_bind_test.go` `TestValidateAndReservePreviewWritesNothing`

#### Scenario: A buyer cannot hold a reservation outside the preview namespace

- **WHEN** a logged-in buyer calls `ValidateAndReserve` through the gateway with a `reservation_id` that does not start with `preview:<own id>:`
- **THEN** the gateway answers HTTP 403 and no row exists
- **VERIFIED BY**: team-promotion `internal/rpc` `TestValidateAndReservePreviewNamespaceDenied`; `team-promotion/internal/rpc/voucher_scope_test.go` `TestValidateAndReservePreviewNamespaceDenied`, `team-promotion/internal/rpc/voucher_scope_test.go` `TestValidateAndReserveAnonymousUnauthenticated`

#### Scenario: A voucher checkout still completes through the saga

- **WHEN** a buyer places an order with a valid voucher and pays
- **THEN** the order is paid with the voucher discount applied and the voucher redemption is committed
- **VERIFIED BY**: platform-e2e `security/promotion_access.feature` `A voucher checkout still completes through the saga`

#### Scenario: A user or admin token cannot bind a reservation
- **WHEN** a principal of type `user` with scope `promotion.reserve`, and an admin principal, each call `BindReservation` for an existing hold
- **THEN** both calls return `PermissionDenied` and the hold stays unbound
- **VERIFIED BY**: team-promotion `internal/rpc` `TestBindReservationRequiresServicePrincipal`

#### Scenario: An anonymous caller cannot bind a reservation
- **WHEN** a call with no principal invokes `BindReservation`
- **THEN** the call returns `Unauthenticated`
- **VERIFIED BY**: team-promotion `internal/rpc` `TestBindReservationRequiresServicePrincipal`
