## MODIFIED Requirements

### Requirement: Suspended and banned users cannot log in

`AuthService.Login` SHALL, after the password verifies, refuse a user whose stored status is `suspended` (with `status_until` after now) or `banned` with `PermissionDenied` and the one generic message `tài khoản bị khóa` for both statuses, with no error details, SHALL create no session and SHALL record the attempt in login history as a failure. The session insert SHALL run in one transaction that re-reads the user's status under a row lock (`FOR SHARE`) and SHALL refuse the same way, inserting no row, when that status is `suspended` or `banned`; the token scopes and the `status` claim SHALL be derived from the status read in that transaction. A wrong password SHALL return the same invalid-credentials error for every status.

#### Scenario: Login enforcement: Banned user is refused after a correct password
- **WHEN** a banned user logs in with the correct password
- **THEN** the call returns `PermissionDenied` with message `tài khoản bị khóa`, no session row is created and login history holds one failed attempt
- **VERIFIED BY**: `identity` `internal/identity` `TestLoginBannedPermissionDenied`

#### Scenario: Login enforcement: Suspended user is refused until the end time
- **WHEN** a user suspended until now + 1 hour logs in with the correct password
- **THEN** the call returns `PermissionDenied` with message `tài khoản bị khóa`, no session row is created and the stored status is still `suspended`
- **VERIFIED BY**: `identity` `internal/identity` `TestLoginSuspendedPermissionDenied`

#### Scenario: Login enforcement: Wrong password reveals no status
- **WHEN** a banned user, a suspended user and an active user each log in with a wrong password
- **THEN** all three calls return the identical invalid-credentials error with the same code and message
- **VERIFIED BY**: `identity` `internal/identity` `TestLoginWrongPasswordNoStatusOracle`

#### Scenario: Login enforcement: Refusal does not leak the reason or note
- **WHEN** a banned user with reason code `scam` and a note, and a suspended user with reason code `scam` and an `until`, are each refused at login
- **THEN** both errors have the identical code `PermissionDenied`, the identical message `tài khoản bị khóa` and no details, and neither contains `scam`, the note or the `until` time
- **VERIFIED BY**: `identity` `internal/rpc` `TestLoginRefusalLeaksNothing`

#### Scenario: Login enforcement: Ban committed during login leaves no live session
- **WHEN** an admin's ban of a user commits after that user's Login passed the status gate and before the session insert, and in a second case the session insert commits before the ban
- **THEN** in the first case the session insert is refused, Login returns `PermissionDenied` with message `tài khoản bị khóa` and the user has 0 session rows; in the second case the ban returns `sessions_revoked` = 1 and the new session is revoked with 1 `SessionRevoked` row
- **VERIFIED BY**: `identity` `internal/store` `TestCreateSessionRechecksStatusUnderLockPG` and `identity` `internal/identity` `TestLoginBanRaceNoLiveSession`

#### Scenario: Login enforcement: Restricted and active users log in
- **WHEN** a restricted user and an active user log in with the correct password
- **THEN** both calls succeed and each creates one session
- **VERIFIED BY**: `identity` `internal/identity` `TestLoginRestrictedAndActiveSucceed`

#### Scenario: Login enforcement: Restriction committed during login limits the token
- **WHEN** an admin's restriction of a seller commits after that seller's Login checked the password and before the session insert
- **THEN** the login succeeds, the token has the seller scopes without `listing.write` and its `status` claim is `restricted`
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/login_restricted_race_test.go` `TestLoginOfASellerRestrictedMeanwhileGetsNoListingWrite`
