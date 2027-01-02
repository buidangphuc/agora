## MODIFIED Requirements

### Requirement: Admin changes a user's status

The row action form SHALL be drawn only with `user.set_status` and SHALL send `AccountAdminService.SetUserStatus` with `user_id`, the chosen `status`, a `reason` of the seven that a caller may name, the optional `note` (at most 500 characters) and, only for SUSPENDED, `until` read as UTC+07:00. The form SHALL send only after a dialog that names the account and the new status was confirmed, and SHALL keep what was typed when the call fails. The server action SHALL re-check the session and `user.set_status` before any gateway call, SHALL refuse locally (no gateway call) when the reason is empty, when SUSPENDED has no end time or an end time not in the future, or when the note is over 500 characters, and SHALL NOT send `until` for another status. On success it SHALL show "Đã cập nhật trạng thái; đã đăng xuất N phiên." with N = `sessions_revoked` and refresh the row. The page SHALL render no action form on the signed-in admin's own row or on a row whose roles include `admin`.

#### Scenario: Users UI: Suspend with an end time
- **WHEN** an admin submits SUSPENDED, reason `fraud`, note "bán hàng giả", end time 2026-10-20 17:00 for a buyer
- **THEN** `SetUserStatus` is called once with `status = USER_STATUS_SUSPENDED`, `reason = USER_STATUS_REASON_FRAUD`, `until = 2026-10-20T10:00:00Z`, and `revalidatePath("/admin/users")` is called once
- **VERIFIED BY**: `apps/admin/src/features/admin/userActions.test.ts` `suspend sends until in UTC+7`

#### Scenario: Users UI: Ban and restrict send no end time
- **WHEN** an admin submits BANNED, then RESTRICTED, each with a reason and a leftover end-time value in the form
- **THEN** both `SetUserStatus` calls carry no `until`
- **VERIFIED BY**: `apps/admin/src/features/admin/userActions.test.ts` `until is sent only for suspended`

#### Scenario: Users UI: Success shows how many sessions ended
- **WHEN** `SetUserStatus` answers `sessions_revoked = 2`
- **THEN** the page shows "Đã cập nhật trạng thái; đã đăng xuất 2 phiên."
- **VERIFIED BY**: `apps/admin/src/features/admin/userActions.test.ts` `reports sessions revoked`

#### Scenario: Users UI: Reinstating shows zero sessions ended
- **WHEN** an admin sets a banned user to ACTIVE with a reason and `SetUserStatus` answers `sessions_revoked = 0`
- **THEN** the action result message is "Đã cập nhật trạng thái; đã đăng xuất 0 phiên." and no `until` is sent
- **VERIFIED BY**: `apps/admin/src/features/admin/userActions.test.ts` `reinstating reports zero sessions`

#### Scenario: Users UI: Invalid input or unknown user from the server is reported
- **WHEN** `SetUserStatus` answers `InvalidArgument` with the raw message "reason_code too long", then `NotFound`
- **THEN** the action returns the error "Dữ liệu không hợp lệ; trạng thái không thay đổi.", then "Không tìm thấy người dùng này; trạng thái không thay đổi.", neither contains the raw message, and neither returns the success message
- **VERIFIED BY**: `apps/admin/src/features/admin/userActions.test.ts` `maps invalid and not found to fixed messages`

#### Scenario: Users UI: Missing reason is refused locally
- **WHEN** an admin submits a status change with no reason code
- **THEN** the confirmation is disabled, and the action refuses an empty reason with "Vui lòng chọn mã lý do." without calling `SetUserStatus`
- **VERIFIED BY**: `apps/admin/src/features/admin/userActions.test.ts` `refuses an empty reason`

#### Scenario: Users UI: Suspension without a future end time is refused locally
- **WHEN** an admin submits SUSPENDED with no end time, then with an end time one minute in the past
- **THEN** both attempts show "Chọn thời điểm kết thúc tạm khóa trong tương lai." and `SetUserStatus` is called zero times
- **VERIFIED BY**: `apps/admin/src/features/admin/userActions.test.ts` `refuses missing or past until`

#### Scenario: Users UI: Note of 501 characters is refused locally
- **WHEN** an admin submits a note of 501 characters
- **THEN** the form shows "Ghi chú tối đa 500 ký tự." and `SetUserStatus` is called zero times; a note of exactly 500 characters is sent
- **VERIFIED BY**: `apps/admin/src/features/admin/userActions.test.ts` `note boundary 500`

#### Scenario: Users UI: Non-admin cannot run the action
- **WHEN** the server action runs with a session whose scopes lack `user.set_status`, or with no session
- **THEN** it returns an error result (no session: a login redirect) and `SetUserStatus` is called zero times
- **VERIFIED BY**: `apps/admin/src/features/admin/userActions.test.ts` `rechecks admin and session`; `apps/admin/src/features/admin/userActions.test.ts` `asks for user.set_status`

#### Scenario: Users UI: Own row and admin rows have no action form
- **WHEN** the list contains the signed-in admin and another user with the `admin` role
- **THEN** neither row renders a status form, and other rows do
- **VERIFIED BY**: `apps/admin/src/features/admin/Users.test.tsx` `hides actions for self and admins`

#### Scenario: Users UI: Server refuses a self or admin target
- **WHEN** `SetUserStatus` answers `FAILED_PRECONDITION`
- **THEN** the page shows "Không thể thay đổi trạng thái của chính bạn hoặc của một quản trị viên khác." and the row is unchanged
- **VERIFIED BY**: `apps/admin/src/lib/gateway/users.test.ts` `maps failed precondition`

#### Scenario: Users UI: Audit service down leaves the user unchanged
- **WHEN** `SetUserStatus` answers `Unavailable` because `audit` is down
- **THEN** the page shows "Hệ thống chưa ghi nhận được thao tác; trạng thái không thay đổi. Vui lòng thử lại sau." and never shows the success message
- **VERIFIED BY**: `apps/admin/src/lib/gateway/users.test.ts` `maps unavailable on set status`

#### Scenario: Users UI: Expired session during the action is sent to login
- **WHEN** `SetUserStatus` answers `Unauthenticated`
- **THEN** the action calls `redirectGuestToLogin("/admin/users")`
- **VERIFIED BY**: `apps/admin/src/features/admin/userActions.test.ts` `redirects on unauthenticated`

#### Scenario: Users UI: Admin suspends a buyer from the users page
- **WHEN** an admin finds a fresh buyer and submits SUSPENDED with reason `fraud` and an end time one hour ahead
- **THEN** the page shows the success message and the buyer's row reads "Tạm khóa" with that end time
- **VERIFIED BY**: `apps/admin/src/app/admin/users/page.test.tsx` `queries once with parsed filters and renders rows (Users UI: Search is forwarded as typed fields)`, `apps/admin/src/features/admin/Users.test.tsx` `renders one row with status and local until (Users UI: Rows show the user columns)`, `apps/admin/src/features/admin/Users.test.tsx` `shows the success message of a status change (Users UI: Admin suspends a buyer from the users page)`, `apps/admin/src/features/admin/userActions.test.ts` `suspend sends until in UTC+7`, `apps/admin/src/features/admin/userActions.test.ts` `reports sessions revoked`, `apps/admin/src/lib/gateway/users.test.ts` `sends until only for SUSPENDED (Users UI: Audit service down leaves the user unchanged)`, `contexts/identity/identity/internal/rpc/accountadmin_test.go` `TestSetUserStatusRequiresAdminScope`

#### Scenario: Users UI: Admin bans then reinstates a buyer
- **WHEN** an admin bans a fresh buyer with reason `abuse`, then sets the same buyer to "Hoạt động" with a reason
- **THEN** the row reads "Cấm" after the first change and "Hoạt động" after the second
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/user_enforcement_ui.feature` `Admin bans then reinstates a buyer`

#### Scenario: Users UI: Admin has no controls on their own row
- **WHEN** the admin searches for their own username
- **THEN** the row has no status form
- **VERIFIED BY**: `apps/admin/src/features/admin/Users.test.tsx` `hides actions for self and admins`

#### Scenario: Users UI: Audit down in the browser leaves the user active
- **WHEN** `audit` is stopped and an admin suspends a fresh buyer
- **THEN** the page shows "Hệ thống chưa ghi nhận được thao tác; trạng thái không thay đổi. Vui lòng thử lại sau." and the buyer can still log in
- **VERIFIED BY**: `apps/admin/src/features/admin/userActions.test.ts` `reports an unrecorded change when the server is unavailable`; `contexts/identity/identity/internal/identity/enforcement_test.go` `TestSetUserStatusAuditDownUnavailableNoChange`
