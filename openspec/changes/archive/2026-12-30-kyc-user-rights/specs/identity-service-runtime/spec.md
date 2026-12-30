## MODIFIED Requirements

### Requirement: Authorization and errors go through the SDK

Every handler SHALL read the caller with the SDK `auth` package, and SHALL authorize before it validates input. `Login`, `Register` and `RefreshSession` SHALL need no principal. `SessionService`, `AddressService` and the self-service `AuthService` RPCs SHALL need an authenticated user principal. `AccountAdminService` SHALL need, per RPC, a user principal with the staff permission `user.view` (`ListUsers`) or `user.set_status` (`SetUserStatus`), and the scope `admin` for `CreateLabeler` and `GetAccountStats`. `GetPublicProfiles` SHALL need a service principal holding `identity.read`. A missing or anonymous principal SHALL return `Unauthenticated`; a wrong principal type or a missing scope SHALL return `PermissionDenied`. Errors SHALL leave through one `grpcx.ErrorTable`: a cancelled request SHALL return `Canceled`, a timed-out request `DeadlineExceeded`, an unmapped unique violation (`23505`) `AlreadyExists`, and any other unmapped error `Internal` with the message `internal error` and no driver text. The explicit messages `tài khoản bị khóa`, `phone number already registered`, `invalid credentials` and the generic refresh message SHALL be unchanged.

#### Scenario: Public RPCs need no principal
- **WHEN** `Register`, `Login` and `RefreshSession` are called over the wire with no principal metadata
- **THEN** none returns `Unauthenticated` for the missing principal
- **VERIFIED BY**: `identity` `internal/rpc` `TestRefreshSessionIsPublic`

#### Scenario: A protected RPC refuses an anonymous or wrong caller
- **WHEN** each protected RPC is called with no principal, with the gateway's anonymous principal, with a user lacking the right of the RPC (admin RPCs) and with a user principal (profile RPC)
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

### Requirement: Identity events go through the SDK outbox

Every write that today enqueues an event (`RevokeSession`, logout, absolute-lifetime revoke, reuse revoke, refresh of a banned or suspended user, `SetUserStatus`, suspension lift) SHALL call `outbox.Store.EnqueueTx` on the transaction of the business write, with `AggregateType` `User`, `AggregateID` the user id, the unchanged `EventID` and the unchanged envelope bytes, so the row commits or rolls back with the write. The `outbox.Relayer` over `kafkax.Producer` SHALL publish the rows to `IDENTITY_EVENTS_TOPIC` keyed by the user id with the headers `event-id`, `event-type`, `x-request-id` and `traceparent`. The service SHALL NOT contain a noop publisher or a flag that stops the relayer, and published rows older than the purge retention SHALL be removed (see the purge requirement). A `UserStatusChanged` row SHALL be published after every `SessionRevoked` row of the same call.

#### Scenario: A revoke commits with its outbox row
- **WHEN** `RevokeSession` runs against Postgres
- **THEN** the session has `revoked = true` and exactly one pending row of type `platform.identity.v1.SessionRevoked` with `aggregate_id` the user id exists, committed in the same transaction
- **VERIFIED BY**: `identity` `internal/store` `TestRevokeEnqueuesOutboxRowAtomically`

#### Scenario: An outbox failure rolls the write back
- **WHEN** the outbox insert fails during a revoke
- **THEN** the session stays active and no outbox row exists
- **VERIFIED BY**: `identity` `internal/store` `TestRevokeRollsBackWhenOutboxFails`

#### Scenario: Both event types share one aggregate and keep order
- **WHEN** `SetUserStatus` suspends a user with 3 active sessions
- **THEN** the 4 rows share `aggregate_type` `User` and the user id, and a relayer pass publishes the 3 `SessionRevoked` records before the `UserStatusChanged` record
- **VERIFIED BY**: `identity` `internal/store` `TestSetUserStatusOutboxOrderPG`

#### Scenario: Published records carry key, topic and headers
- **WHEN** the relayer publishes a `SessionRevoked` row enqueued with a request id and a trace
- **THEN** the record is on `IDENTITY_EVENTS_TOPIC`, its key is the user id, its value equals the stored envelope bytes, and it has the headers `event-id`, `event-type`, `x-request-id` and `traceparent`
- **VERIFIED BY**: `identity` `internal/app` `TestRelayedRecordCarriesKeyTopicAndHeaders`

#### Scenario: A broker outage keeps rows pending and retries without a limit
- **WHEN** the publisher fails 12 times with a transient error and then succeeds
- **THEN** the row is still pending after the 12th failure, is never parked, and is published on the 13th attempt
- **VERIFIED BY**: `identity` `internal/app` `TestTransientPublishFailuresNeverPark`

#### Scenario: The event payload stays minimal
- **WHEN** a `UserStatusChanged` envelope is decoded after a ban with a note
- **THEN** its fields are only the contract fields and the serialized payload contains neither the note text nor the username
- **VERIFIED BY**: `identity` `internal/events` `TestUserStatusChangedPayloadMinimal`

#### Scenario: A refused caller leaves no outbox row
- **WHEN** a caller without `user.set_status` calls `SetUserStatus` on a user with active sessions
- **THEN** the call returns `PermissionDenied`, the user and sessions are unchanged and the outbox holds 0 new rows
- **VERIFIED BY**: `identity` `internal/rpc` `TestSetUserStatusRequiresAdminScope`

#### Scenario: Relay failure logs carry a fingerprint, not the user id
- **WHEN** a row of user `u-123` fails to publish with `LOG_KEY_FP_SECRET=s3cret`
- **THEN** the log line carries `key_fp` equal to the first 12 hex of HMAC-SHA256(`s3cret`, `u-123`) and the whole captured output does not contain `u-123`
- **VERIFIED BY**: `identity` `internal/events` `TestRelayLogsFingerprintNotUserID`

### Requirement: Privileged status changes are audit-first through the SDK gate

`SetUserStatus` SHALL ask for the staff permission `user.set_status` before an audit write, and SHALL run its change only through `auditx.Gate.Do`, so the audit write precedes the change, and a write error or a write timeout SHALL return `Unavailable` with the message `audit trail unavailable` without calling the change. The audit client SHALL send principal id `service-identity`, type `service` and scope `audit.write`. The gate logs SHALL contain no `target_id` and no error text.

#### Scenario: An audit failure refuses the change with the SDK message
- **WHEN** the audit writer returns an error during `SetUserStatus`
- **THEN** the call returns `Unavailable` with the message `audit trail unavailable` and the user row, sessions and outbox are unchanged
- **VERIFIED BY**: `identity` `internal/identity` `TestSetUserStatusAuditDownUnavailableNoChange`

#### Scenario: The audit gate logs no target and no cause
- **WHEN** the audit write fails for a user whose id is `u-secret`
- **THEN** the captured log contains `action` and `target_type` and does not contain `u-secret` or the writer's error text
- **VERIFIED BY**: `identity` `internal/identity` `TestAuditGateLogsNoTargetID`

#### Scenario: A caller without the admin scope triggers no audit write
- **WHEN** a principal without `user.set_status`, and in a second case no principal, calls `SetUserStatus`
- **THEN** the first call returns `PermissionDenied`, the second returns `Unauthenticated`, and the fake audit writer receives 0 calls
- **VERIFIED BY**: `identity` `internal/rpc` `TestSetUserStatusRequiresAdminScope`

#### Scenario: The audit client sends the service principal
- **WHEN** the audit writer writes an event while the incoming request carries an admin principal
- **THEN** the server side of the fake audit service receives `service-identity`, `service` and `audit.write` and not the admin principal
- **VERIFIED BY**: `identity` `internal/upstream` `TestAuditUsesServicePrincipal`
