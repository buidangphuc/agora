## ADDED Requirements

### Requirement: An erased account is shown as deleted

The users page SHALL show the status "Đã xóa" for an account that `ListUsers` reports as `USER_STATUS_DELETED`, and SHALL render no status form on its row. When `SetUserStatus` refuses an account that was erased after the page was loaded, `identity` SHALL name the `ErrorInfo` reason `USER_ERASED` (domain `identity.platform`) and the page SHALL show its own message for it.

#### Scenario: Users UI: An erased account has a label and no form
- **WHEN** the list holds an erased account and an active one
- **THEN** the erased row reads "Đã xóa" and has no status form, and the active row reads "Hoạt động" and has one
- **VERIFIED BY**: `apps/admin/src/features/admin/UsersErased.test.tsx` `labels the erased account and offers no status form for it`, `apps/admin/src/lib/gateway/usersErased.test.ts` `reads USER_STATUS_DELETED as deleted and not as active`

#### Scenario: Users UI: A status change of an account erased meanwhile is refused
- **WHEN** an admin submits the status form of a row that was loaded before the account was erased
- **THEN** `SetUserStatus` fails `FAILED_PRECONDITION` with the reason `USER_ERASED`, the page shows "Tài khoản này đã bị xóa; không thể thay đổi trạng thái." and the account stays deleted
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/set_status_erased_test.go` `TestSetUserStatusOnAnErasedUserIsRefusedWithoutAudit`, `contexts/identity/identity/internal/rpc/accountadmin_erased_reason_test.go` `TestSetUserStatusNamesTheErasedAccountAsTheReason`, `apps/admin/src/features/admin/userActionsErased.test.ts` `a refusal with the reason %s of %s has its text`
