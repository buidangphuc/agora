## ADDED Requirements

### Requirement: A work account cannot ask for its deletion

`RequestAccountDeletion` SHALL refuse an account with the role `staff` or `admin` with `FAILED_PRECONDITION`, decided under the lock of the user row, and SHALL store and audit nothing. Cancelling a request that is already pending SHALL stay possible; for these roles, read from the account and not from the token, it SHALL be audited as before.

#### Scenario: Work account deletion: Refused
- **WHEN** a member without a group and the only owner ask with the right password
- **THEN** both fail with `FAILED_PRECONDITION`, no deletion is pending and no session is revoked
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_deletion_test.go` `TestAWorkAccountCannotAskForItsDeletion`

#### Scenario: Work account deletion: Cancel
- **WHEN** an owner with a pending request from before cancels it
- **THEN** the deletion is off and the audit log has `account.deletion_cancel`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_deletion_test.go` `TestAnOwnerCancelsAnOldRequest`
