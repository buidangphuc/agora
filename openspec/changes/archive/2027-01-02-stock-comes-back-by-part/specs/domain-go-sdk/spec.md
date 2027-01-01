## MODIFIED Requirements

### Requirement: listing serves gRPC with the SDK chain, principal checks and error table

`listing` SHALL build its server with `grpcx.NewServer` and register `ListingService` on it, resolving the caller from the gateway-forwarded `x-principal-id`, `x-principal-type` and `x-principal-scopes` metadata with the SDK `auth` interceptor. The authorization matrix SHALL be: `listing.read` for reads, `listing.write` for writes of the owner (only the owner for update and delete), a user with `moderation.decide` for `ModerateListing` and `moderation.view` for `ListModerationQueue`, and a SERVICE principal with `listing.write` for `ReserveStock`, `ReleaseStock`, `CommitReservation` and `ReturnStock`. No principal SHALL give `Unauthenticated`; a missing scope or a principal of the wrong type SHALL give `PermissionDenied`. Every handler SHALL return errors through `grpcx.Status` with one ordered error table: domain sentinels keep their current codes and messages; a PostgreSQL unique violation (SQLSTATE 23505) SHALL give `AlreadyExists`; a cancelled context SHALL give `Canceled`; an expired deadline SHALL give `DeadlineExceeded`; any other error SHALL give `Internal` "internal error" with no driver or upstream text. gRPC reflection SHALL be off unless `GRPC_REFLECTION_ENABLED=true`.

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

#### Scenario: Stock return: A user principal cannot return units
- **WHEN** the seller of a listing, a principal of type `user` with `listing.write`, calls ReturnStock for a committed reservation of it
- **THEN** it returns `PermissionDenied` and the stock is unchanged
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/return_stock_test.go` `TestOnlyAServiceReturnsUnits`
