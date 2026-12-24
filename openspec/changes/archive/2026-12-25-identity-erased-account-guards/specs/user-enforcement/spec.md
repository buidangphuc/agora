## ADDED Requirements

### Requirement: Deleted is a final status

`SetUserStatus` SHALL refuse an account with status `deleted` with `FailedPrecondition` before it writes an audit event, and SHALL check the status again under the row lock of its transaction. It SHALL NOT accept `USER_STATUS_DELETED` as the new status. `ListUsers` SHALL report an erased account as `USER_STATUS_DELETED` and SHALL accept that status as a filter.

#### Scenario: User enforcement: An erased account keeps its status
- **WHEN** an admin calls `SetUserStatus` with `ACTIVE`, `RESTRICTED`, `SUSPENDED` or `BANNED` on an erased account
- **THEN** each call returns `FailedPrecondition`, the account stays `deleted`, and no audit event, `UserStatusChanged` or `SessionRevoked` row is written
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/set_status_erased_test.go` `TestSetUserStatusOnAnErasedUserIsRefusedWithoutAudit`, `contexts/identity/identity/internal/store/set_status_erased_pg_test.go` `TestSetStatusOnAnErasedUserIsRefusedAndKeepsItDeleted_Postgres`

#### Scenario: User enforcement: An erasure during the status change wins
- **WHEN** the erasure commits after the audit event of `SetUserStatus` was written and before its transaction
- **THEN** the call returns `FailedPrecondition`, the account stays `deleted` and no `UserStatusChanged` row is written
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/set_status_erased_test.go` `TestSetUserStatusOfAUserErasedDuringTheAuditIsRefused`

#### Scenario: User enforcement: Admin finds erased accounts by status
- **WHEN** an admin lists users with status `DELETED`
- **THEN** the response holds only erased accounts, each with status `USER_STATUS_DELETED`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/accountadmin_deleted_status_test.go` `TestListUsersReportsAndFiltersErasedAccountsAsDeleted`

#### Scenario: User enforcement: Admin cannot set the deleted status
- **WHEN** an admin calls `SetUserStatus` with status `DELETED`
- **THEN** the call returns `InvalidArgument` and the status is unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/accountadmin_deleted_status_test.go` `TestAnAdminCannotSetTheDeletedStatus`
