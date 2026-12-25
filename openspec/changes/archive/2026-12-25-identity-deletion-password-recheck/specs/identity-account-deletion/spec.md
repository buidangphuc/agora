## MODIFIED Requirements

### Requirement: Request account deletion with password re-authentication

`PrivacyService.RequestAccountDeletion` SHALL accept a USER principal only, take the user id from the principal,
verify `password` against the stored hash, check open obligations, and then set `deletion_requested_at` to now and
`erase_after` to now plus the cancel window (48 h by default). The transaction that schedules the deletion SHALL lock the user
row and compare the stored password hash with the one that the password was checked against. When the hash differs the call SHALL
fail like a wrong password, and SHALL schedule nothing and revoke no session, also when a deletion is already pending. The system SHALL reject an anonymous caller with
`UNAUTHENTICATED` and a service principal with `PERMISSION_DENIED`.

#### Scenario: Buyer with no obligations schedules deletion

- **WHEN** a signed-in buyer with no open orders, returns, balance or payouts calls `RequestAccountDeletion` with the correct password
- **THEN** the response carries `erase_after` equal to the request time plus 48 h (within 5 s) and `GetAccountDeletionStatus` returns `pending = true` with the same `erase_after`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionBuyerWithNoObligationsSchedules`

#### Scenario: Wrong password schedules nothing

- **WHEN** a signed-in user calls `RequestAccountDeletion` with a wrong password
- **THEN** the call fails `PERMISSION_DENIED`, `deletion_requested_at` stays null and no obligation RPC is called
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionWrongPasswordSchedulesNothing`

#### Scenario: Empty password is rejected

- **WHEN** a signed-in user calls `RequestAccountDeletion` with an empty password
- **THEN** the call fails `INVALID_ARGUMENT` and nothing is scheduled
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionEmptyPasswordRejected`

#### Scenario: Anonymous caller is unauthenticated

- **WHEN** a caller without a token calls `RequestAccountDeletion` through the gateway
- **THEN** the call fails `UNAUTHENTICATED` and no row changes
- **VERIFIED BY**: `edge/gateway/internal/edge/privacy_deletion_test.go` `TestIdentityAccountDeletionAnonymousRequestIsRejectedAtTheEdge`

#### Scenario: Service principal is denied

- **WHEN** a service principal calls `RequestAccountDeletion` directly on `identity`
- **THEN** the call fails `PERMISSION_DENIED` and no row changes
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionServicePrincipalDenied`

#### Scenario: Repeated request keeps the first deadline

- **WHEN** a user with deletion already pending calls `RequestAccountDeletion` again with the correct password
- **THEN** the response returns the original `erase_after` unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionRepeatedKeepsFirstDeadline`, `contexts/identity/identity/internal/store/account_deletion_pg_test.go` `TestScheduleDeletionKeepsFirstDeadline`

#### Scenario: A password replaced during the deletion request refuses it

- **WHEN** a `ChangePassword` of the same user commits between the password check of a `RequestAccountDeletion` and its write
- **THEN** the call fails with the same error as a wrong password, a pending deletion is neither created nor changed, and the session that changed the password stays active
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_deletion_password_race_pg_test.go` `TestDeletionRequestThatCheckedAReplacedPasswordIsRefused_Postgres`
