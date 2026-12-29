## ADDED Requirements

### Requirement: Upstream calls use the SDK clients and moderation fails closed

ai screening SHALL be called through `upstream.NewClient` with the service principal `service-listing`, type `service`, scope `ai.classify`, replacing any incoming principal, bounded by `UPSTREAM_AI_TIMEOUT_SECONDS` and by the inbound deadline minus 500 ms. An AI error or a timeout SHALL send the listing to `pending_review` (unchanged); an unset `UPSTREAM_AI_ADDR` is refused at start-up (no fallback). The audited action (`ModerateListing`) SHALL run through `auditx.Gate.Do`: the audit event (`listing.moderate`, target type `listing`, same metadata keys as before) SHALL be written before the change; on any write failure or timeout the RPC SHALL return `Unavailable` with message `audit trail unavailable`, the listing SHALL be unchanged and no outbox row SHALL be written; the message SHALL NOT contain the audit address or cause.

#### Scenario: Domain SDK: Screening calls present the service principal
- **WHEN** a seller publishes a listing and ai (fake) records the call metadata
- **THEN** the metadata has `x-principal-id` `service-listing`, `x-principal-type` `service`, `x-principal-scopes` `ai.classify` and nothing of the seller
- **VERIFIED BY**: `listing` `internal/screen` `TestScreenListingUsesServicePrincipal`

#### Scenario: Domain SDK: A hung ai is cut off at the bound
- **WHEN** ai does not answer within 300 ms with `UPSTREAM_AI_TIMEOUT_SECONDS=0.3`
- **THEN** the call returns `DeadlineExceeded` within 2 s and the publish falls back to `pending_review`
- **VERIFIED BY**: `listing` `internal/screen` `TestScreenListingTimeoutBounded`

#### Scenario: Domain SDK: A moderation decision is refused when audit is down
- **WHEN** `audit` returns an error and a member with `moderation.decide` approves, rejects and bans listings
- **THEN** each call returns `Unavailable`, the listings are unchanged and 0 outbox rows are added
- **VERIFIED BY**: `listing` `internal/rpc` `TestStaffModerationIsAuditedFirst`

#### Scenario: Domain SDK: The audit failure message hides the cause
- **WHEN** the audit write fails with an error text containing `10.0.0.9`
- **THEN** the returned message is exactly `audit trail unavailable`
- **VERIFIED BY**: `listing` `internal/rpc` `TestAuditFailureHidesCause`

#### Scenario: Domain SDK: An owner write does not touch audit
- **WHEN** a seller updates their own listing while `audit` is down
- **THEN** the RPC returns OK and the audit fake received 0 calls
- **VERIFIED BY**: `listing` `internal/rpc` `TestOwnerUpdateIndependentOfAudit`

## REMOVED Requirements

### Requirement: Upstream calls use the SDK clients and audited actions fail closed
**Reason**: The audited admin edit and delete of a listing are gone.
**Migration**: See "Upstream calls use the SDK clients and moderation fails closed".

## MODIFIED Requirements

### Requirement: listing serves gRPC with the SDK chain, principal checks and error table

`listing` SHALL build its server with `grpcx.NewServer` and register `ListingService` on it, resolving the caller from the gateway-forwarded `x-principal-id`, `x-principal-type` and `x-principal-scopes` metadata with the SDK `auth` interceptor. The authorization matrix SHALL stay as it is: `listing.read` for reads, `listing.write` for writes of the owner (only the owner for update and delete), a user with `moderation.decide` for `ModerateListing` and `moderation.view` for `ListModerationQueue`, and a SERVICE principal with `listing.write` for `ReserveStock`, `ReleaseStock` and `CommitReservation`. No principal SHALL give `Unauthenticated`; a missing scope or a principal of the wrong type SHALL give `PermissionDenied`. Every handler SHALL return errors through `grpcx.Status` with one ordered error table: domain sentinels keep their current codes and messages; a PostgreSQL unique violation (SQLSTATE 23505) SHALL give `AlreadyExists`; a cancelled context SHALL give `Canceled`; an expired deadline SHALL give `DeadlineExceeded`; any other error SHALL give `Internal` "internal error" with no driver or upstream text. gRPC reflection SHALL be off unless `GRPC_REFLECTION_ENABLED=true`.

#### Scenario: Domain SDK: A call without a principal is Unauthenticated
- **WHEN** an RPC that requires a scope (CreateListing, UpdateListing, ModerateListing, ReserveStock) is called with no `x-principal-id`
- **THEN** each returns `Unauthenticated`
- **VERIFIED BY**: `listing` `internal/rpc` `TestRPCsWithoutPrincipalAreUnauthenticated`

#### Scenario: Domain SDK: A user principal cannot call a reservation RPC
- **WHEN** a seller principal of type `user` holding `listing.write` calls ReserveStock, ReleaseStock and CommitReservation
- **THEN** each returns `PermissionDenied` and the stock is unchanged
- **VERIFIED BY**: `listing` `internal/rpc` `TestUserPrincipalCannotCallReservationRPCs`

#### Scenario: Domain SDK: A seller cannot moderate
- **WHEN** a seller principal without a moderation permission calls ModerateListing and ListModerationQueue
- **THEN** each returns `PermissionDenied` and no audit write is attempted
- **VERIFIED BY**: `listing` `internal/rpc` `TestSellerCannotModerateOrReadQueue`

#### Scenario: Domain SDK: A unique violation is AlreadyExists
- **WHEN** a store call returns a `pgconn.PgError` with SQLSTATE 23505 that no sentinel wraps
- **THEN** the RPC returns `AlreadyExists` and the message does not contain the constraint name
- **VERIFIED BY**: `listing` `internal/rpc` `TestUniqueViolationMapsAlreadyExists`

#### Scenario: Domain SDK: Cancelled and expired calls keep their codes
- **WHEN** the handler's context is cancelled mid-call, and in a second case its deadline expires
- **THEN** the first returns `Canceled` and the second `DeadlineExceeded`, neither is logged at error level
- **VERIFIED BY**: `listing` `internal/rpc` `TestContextErrorsKeepTheirCodes`

#### Scenario: Domain SDK: An unknown error hides driver text
- **WHEN** a store call fails with an error whose text is `connection to 10.0.0.9 refused`
- **THEN** the RPC returns `Internal` with message `internal error`, which does not contain `10.0.0.9`
- **VERIFIED BY**: `listing` `internal/rpc` `TestInternalErrorHidesDriverText`

#### Scenario: Domain SDK: Domain sentinels keep their codes
- **WHEN** a GetListing for an unknown id, a UpdateListing on a `held` listing by its owner, and a ReserveStock for a released `reservation_id` are called
- **THEN** they return `NotFound` "not_found", `FailedPrecondition` and `FailedPrecondition` respectively
- **VERIFIED BY**: `listing` `internal/rpc` `TestDomainSentinelsKeepCodes`

#### Scenario: Domain SDK: Reflection is off by default
- **WHEN** the server is built from settings with `GRPC_REFLECTION_ENABLED` unset and a client lists services over reflection
- **THEN** the call returns `Unimplemented`
- **VERIFIED BY**: `listing` `internal/app` `TestReflectionOffByDefault`

### Requirement: Page sizes use the SDK clamp and cursors keep their format

`ListListings`, `ListMyListings` and `ListModerationQueue` SHALL clamp the requested page size with `pagination.Clamp(size, 50, 100)`: a size of 0 or less gives 50 and a size above 100 gives 100. The keyset cursors of `ListMyListings` (the last listing id) and of the moderation queue (the opaque `(submitted_at, id)` cursor) SHALL keep their format, so a cursor issued before the move to the SDK SHALL still be accepted. The cursor of `ListListings` is specified in `listing-read-visibility`. A cursor that the store did not issue SHALL return `InvalidArgument`.

#### Scenario: Domain SDK: Page size defaults and caps
- **WHEN** ListListings is called with page size 0, 100, 101 and -5 over 150 published listings
- **THEN** the page lengths are 50, 100, 100 and 50
- **VERIFIED BY**: `listing` `internal/store` `TestPageSizeClamp`

#### Scenario: Domain SDK: A cursor issued before the migration is still accepted
- **WHEN** ListMyListings is called with the listing-id cursor value and ListModerationQueue with a cursor string captured from the pre-migration code
- **THEN** both return the page that follows the cursor with the same ordering as before
- **VERIFIED BY**: `listing` `internal/store` `TestExistingCursorFormatsAccepted`

#### Scenario: Domain SDK: A malformed queue cursor is rejected
- **WHEN** a moderator calls ListModerationQueue with cursor `not-a-cursor`
- **THEN** the RPC returns `InvalidArgument`
- **VERIFIED BY**: `listing` `internal/rpc` `TestListModerationQueueInvalidCursor`
