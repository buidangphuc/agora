## MODIFIED Requirements

### Requirement: An expired suspension is lifted at login

When a user whose status is `suspended` and whose `status_until` is at or before now logs in with the correct password, `Login` SHALL, in one transaction, set status `active` and clear reason and until with a conditional update (`status = 'suspended' AND status_until <= now`), enqueue exactly one `UserStatusChanged` with status `active`, previous status `suspended` and reason code `suspension_expired`, and then issue the session normally. When the conditional update changes 0 rows, `Login` SHALL NOT treat the suspension as lifted: it SHALL re-read the user and run the status gate again on the fresh status (proceed for `active` or `restricted`, refuse for `suspended` or `banned`). The lift SHALL NOT write an `audit` event. The session sweeper SHALL lift every expired suspension in the same way, without an audit event, once per sweep interval (1 hour); one user that fails SHALL NOT stop the others. `RefreshSession` SHALL NOT lift one.

#### Scenario: Login enforcement: Expired suspension is lifted
- **WHEN** a user suspended until 1 second ago logs in with the correct password
- **THEN** the login succeeds, the user has status `active`, and the outbox holds exactly 1 `UserStatusChanged` with previous status `suspended` and reason code `suspension_expired`
- **VERIFIED BY**: `identity` `internal/identity` `TestLoginLiftsExpiredSuspension`

#### Scenario: Login enforcement: Suspension ending exactly now is lifted
- **WHEN** a user whose `status_until` equals the service clock logs in with the correct password
- **THEN** the login succeeds and the status becomes `active`
- **VERIFIED BY**: `identity` `internal/identity` `TestLoginSuspensionBoundaryIsLifted`

#### Scenario: Login enforcement: Concurrent logins lift once
- **WHEN** two logins with the correct password for the same expired suspension run concurrently
- **THEN** both succeed (the second sees 0 updated rows, re-reads status `active` and proceeds) and exactly 1 `UserStatusChanged(ACTIVE)` is in the outbox
- **VERIFIED BY**: `identity` `internal/store` `TestLiftExpiredSuspensionOnceUnderConcurrencyPG`

#### Scenario: Login enforcement: Ban racing the lift refuses the login
- **WHEN** a user's suspension has expired and an admin bans the user after Login read the expired suspension and before the conditional lift runs
- **THEN** the lift updates 0 rows, Login returns `PermissionDenied` with message `tài khoản bị khóa`, no session is created, the status is still `banned` and the outbox holds no `UserStatusChanged` with reason code `suspension_expired`
- **VERIFIED BY**: `identity` `internal/identity` `TestLoginLiftMissRereadsStatus`

#### Scenario: Login enforcement: Failed lift fails the login closed
- **WHEN** the lift transaction fails with a database error during a login by a user with an expired suspension
- **THEN** the call returns `Unavailable`, no session is created and the status is still `suspended`
- **VERIFIED BY**: `identity` `internal/identity` `TestLoginLiftFailureFailsClosed`

#### Scenario: Login enforcement: Lift writes no audit event
- **WHEN** an expired suspension is lifted at login
- **THEN** the fake audit writer receives 0 calls
- **VERIFIED BY**: `identity` `internal/identity` `TestLoginLiftNotAudited`

#### Scenario: Login enforcement: A banned user is never lifted by time
- **WHEN** a banned user with `status_until` in the past logs in with the correct password
- **THEN** the call returns `PermissionDenied` and the status is still `banned`
- **VERIFIED BY**: `identity` `internal/identity` `TestLoginBannedNeverLifted`

#### Scenario: Login enforcement: The sweep lifts an expired suspension without a login
- **WHEN** the sweeper runs for a user suspended until one second ago, a user suspended until later, and a user who was banned after the list was read, while the first user logs in at the same time
- **THEN** the first user is active with exactly one `UserStatusChanged` with the reason `suspension_expired`, and the other two are unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/store/suspension_sweep_pg_test.go` `TestLiftExpiredSuspensionsSweep`

#### Scenario: Login enforcement: A user that fails does not stop the sweep
- **WHEN** the lift of one of three due users fails
- **THEN** the other two are lifted and the next sweep tries the failed one again
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/suspension_sweep_test.go` `TestLiftExpiredSuspensionsGoesOnAfterAFailure`

#### Scenario: Login enforcement: A suspended seller is back after the sweep without a login
- **WHEN** a seller is suspended for a few seconds and does not log in
- **THEN** after the next sweep the listings of the seller are public again
- **VERIFIED BY**: `contexts/catalog/listing/internal/events/identity_test.go` `TestUserStatusChangedActiveRestores`; `contexts/identity/identity/internal/app/run_test.go` `TestSuspensionSweepRunsAtStartAndAnnouncesTheActiveUser`; `contexts/catalog/listing/internal/store/seller_hold_test.go` `TestRestoreSellerListingsReturnsPriorStatus`
