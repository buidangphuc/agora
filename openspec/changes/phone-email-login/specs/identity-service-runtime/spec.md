## MODIFIED Requirements

### Requirement: The first admin is still seeded only on request

When `SEED_ADMIN_ENABLED=true`, `app.Run` SHALL ensure the admin account on the already migrated database before serving, using `SEED_ADMIN_EMAIL` and `SEED_ADMIN_PASSWORD`, and SHALL log a seeding error as a warning without the password. When it is unset or false it SHALL create no account.

#### Scenario: Default configuration creates no admin
- **WHEN** the migrations have run and `app.Run` starts without `SEED_ADMIN_ENABLED`
- **THEN** the `users` table has 0 rows with role `admin`
- **VERIFIED BY**: `identity` `internal/app` `TestRunSeedsNoAdminByDefault`

#### Scenario: Enabled seeding creates the admin once
- **WHEN** `app.Run` starts twice with `SEED_ADMIN_ENABLED=true` and a 12-character password
- **THEN** exactly one admin user exists and `Login` with those credentials returns an `admin` scope
- **VERIFIED BY**: `identity` `internal/app` `TestRunSeedsAdminOnce`

### Requirement: Authorization and errors go through the SDK

Every handler SHALL read the caller with the SDK `auth` package, and SHALL authorize before it validates input. `Login`, `Register` and `RefreshSession` SHALL need no principal. `SessionService`, `AddressService` and the self-service `AuthService` RPCs SHALL need an authenticated user principal. `AccountAdminService` SHALL need scope `admin`. `GetPublicProfiles` SHALL need a service principal holding `identity.read`. A missing or anonymous principal SHALL return `Unauthenticated`; a wrong principal type or a missing scope SHALL return `PermissionDenied`. Errors SHALL leave through one `grpcx.ErrorTable`: a cancelled request SHALL return `Canceled`, a timed-out request `DeadlineExceeded`, an unmapped unique violation (`23505`) `AlreadyExists`, and any other unmapped error `Internal` with the message `internal error` and no driver text. The explicit messages `tài khoản bị khóa`, `phone number already registered`, `invalid credentials` and the generic refresh message SHALL be unchanged.

#### Scenario: Public RPCs need no principal
- **WHEN** `Register`, `Login` and `RefreshSession` are called over the wire with no principal metadata
- **THEN** none returns `Unauthenticated` for the missing principal
- **VERIFIED BY**: `identity` `internal/rpc` `TestRefreshSessionIsPublic`

#### Scenario: A protected RPC refuses an anonymous or wrong caller
- **WHEN** each protected RPC is called with no principal, with the gateway's anonymous principal, with a user lacking `admin` (admin RPCs) and with a user principal (profile RPC)
- **THEN** the no-principal and anonymous calls return `Unauthenticated` and the others return `PermissionDenied`
- **VERIFIED BY**: `identity` `internal/rpc` `TestAuthorizationBoundary`

#### Scenario: Authorization precedes validation
- **WHEN** a non-admin calls `SetUserStatus` and `ListUsers` with invalid input
- **THEN** both return `PermissionDenied` and the fake audit writer receives 0 calls
- **VERIFIED BY**: `identity` `internal/rpc` `TestSetUserStatusRequiresAdminScope` and `identity` `internal/rpc` `TestListUsersRequiresAdminScope`

#### Scenario: A cancelled request returns Canceled
- **WHEN** a client cancels `ListSessions` while the repository blocks
- **THEN** the call ends with code `Canceled`
- **VERIFIED BY**: `identity` `internal/rpc` `TestCanceledRequestMapsToCanceled`

#### Scenario: A timed-out request returns DeadlineExceeded
- **WHEN** a client calls `ListSessions` with a 50 ms deadline while the repository blocks
- **THEN** the call ends with code `DeadlineExceeded`
- **VERIFIED BY**: `identity` `internal/rpc` `TestDeadlineExceededMapsToDeadlineExceeded`

#### Scenario: A duplicate username returns the explicit message
- **WHEN** a user registers with a phone number that exists
- **THEN** the call returns `AlreadyExists` with the message `phone number already registered` and the reason `PHONE_TAKEN`
- **VERIFIED BY**: `identity` `internal/rpc` `TestRegisterDuplicateUsernameMessage`

#### Scenario: An unmapped unique violation returns AlreadyExists
- **WHEN** a fake store returns a `23505` error that no sentinel claims during `CreateAddress`
- **THEN** the call returns `AlreadyExists` and the message does not contain the constraint name
- **VERIFIED BY**: `identity` `internal/rpc` `TestUniqueViolationMapsToAlreadyExists`

#### Scenario: A storage failure is generic and not leaked
- **WHEN** a fake store fails with an error whose text contains `password=secret`
- **THEN** the call returns `Internal` with the message `internal error` and neither the response nor the captured log line returned to the client contains `password=secret`
- **VERIFIED BY**: `identity` `internal/rpc` `TestAddressHandlerInternalErrorsAreGeneric`

#### Scenario: A panicking handler does not stop the server
- **WHEN** a repository panics during one call and a second call follows
- **THEN** the first returns `Internal` and the second succeeds
- **VERIFIED BY**: `identity` `internal/rpc` `TestPanicIsRecoveredAsInternal`

#### Scenario: Reflection is not served by default
- **WHEN** a running service built from default settings is asked to list services over reflection
- **THEN** the call returns `Unimplemented`
- **VERIFIED BY**: `identity` `internal/app` `TestReflectionOffByDefault`

#### Scenario: Locked accounts keep their message
- **WHEN** a banned user logs in with the correct password
- **THEN** the call returns `PermissionDenied` with the message `tài khoản bị khóa`
- **VERIFIED BY**: `identity` `internal/rpc` `TestLoginBannedKeepsLockedMessage`
