## ADDED Requirements

### Requirement: An erased account is shown as deleted

The users page SHALL show the status "Đã xóa" for an account that `ListUsers` reports as `USER_STATUS_DELETED`, and SHALL render no status form on its row.

#### Scenario: Users UI: An erased account has a label and no form
- **WHEN** the list holds an erased account and an active one
- **THEN** the erased row reads "Đã xóa" and has no status form, and the active row reads "Hoạt động" and has one
- **VERIFIED BY**: `apps/admin/src/features/admin/UsersErased.test.tsx` `labels the erased account and offers no status form for it`, `apps/admin/src/lib/gateway/usersErased.test.ts` `reads USER_STATUS_DELETED as deleted and not as active`

#### Scenario: Users UI: A status change of an account erased meanwhile is refused
- **WHEN** an admin submits the status form of a row that was loaded before the account was erased
- **THEN** `SetUserStatus` fails `FAILED_PRECONDITION`, the page module reports the refusal and the account stays deleted
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/set_status_erased_test.go` `TestSetUserStatusOnAnErasedUserIsRefusedWithoutAudit`, `apps/admin/src/lib/gateway/users.test.ts` `maps failed precondition`
