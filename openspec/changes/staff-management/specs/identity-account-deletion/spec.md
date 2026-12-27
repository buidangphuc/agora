## ADDED Requirements

### Requirement: A work account cannot ask for its deletion

`RequestAccountDeletion` SHALL refuse an account with the role `staff` or `admin` with `FAILED_PRECONDITION`, decided under the lock of the user row, and SHALL store and audit nothing. Cancelling a request that is already pending SHALL stay possible; for these roles, read from the account and not from the token, it SHALL be audited as before. The erasure of a pending request SHALL leave an account with the role `admin` pending while no other active owner without a pending deletion exists.

#### Scenario: Work account deletion: Refused
- **WHEN** a member without a group and the only owner ask with the right password
- **THEN** both fail with `FAILED_PRECONDITION`, no deletion is pending and no session is revoked
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_deletion_test.go` `TestAWorkAccountCannotAskForItsDeletion`; `contexts/identity/identity/internal/store/staff_protect_pg_test.go` `TestAWorkAccountIsNotScheduledForDeletion`

#### Scenario: Work account deletion: Cancel
- **WHEN** an owner with a pending request from before cancels it
- **THEN** the deletion is off and the audit log has `account.deletion_cancel`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_deletion_test.go` `TestAnOwnerCancelsAnOldRequest`

#### Scenario: Work account deletion: Last owner
- **WHEN** the request of the only owner falls due
- **THEN** the account is not erased and the request stays pending
- **VERIFIED BY**: `contexts/identity/identity/internal/store/staff_owner_pg_test.go` `TestTheLastOwnerIsNotErased`
