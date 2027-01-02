# admin-user-enforcement-ui Specification

## Purpose
Admin-only frontend page to find users and change their enforcement status (active, restricted, suspended, banned).

## Requirements

### Requirement: The users page opens with user.view

`/admin/users` SHALL call `redirectGuestToLogin("/admin/users", searchParams)` when there is no session principal or token, SHALL render "Không có quyền" when the principal lacks `user.view`, and SHALL NOT call the gateway in either case. When the gateway answers `PermissionDenied` the page SHALL render the same refusal, and when it answers `Unauthenticated` the page SHALL call `redirectGuestToLogin`. The page metadata SHALL set `referrer` to `no-referrer`.

#### Scenario: Users UI: Anonymous visitor is redirected to login
- **WHEN** a request with no session cookie opens `/admin/users?query=an`
- **THEN** the page calls `redirectGuestToLogin` with path `/admin/users` and search params `query=an`, and `ListUsers` is called zero times
- **VERIFIED BY**: `apps/admin/src/app/admin/users/page.test.tsx` `redirects an anonymous visitor to login`

#### Scenario: Users UI: Anonymous browser visit
- **WHEN** a visitor with no session opens `/admin/users` in the browser
- **THEN** the browser lands on `/login` with a `returnUrl` for `/admin/users`
- **VERIFIED BY**: `apps/admin/src/app/admin/users/page.test.tsx` `redirects an anonymous visitor to login`

#### Scenario: Users UI: Non-admin sees the 403 result
- **WHEN** a signed-in person without `user.view` opens `/admin/users`
- **THEN** the person is refused with "Không có quyền" and `ListUsers` is called zero times
- **VERIFIED BY**: `apps/admin/src/app/admin/users/page.test.tsx` `non-admin sees 403 (Referrer hygiene: signed-in non-admin still sees the 403 view) (Users UI: Non-admin sees the 403 result)`

#### Scenario: Users UI: A buyer opening the page in the browser is refused
- **WHEN** a signed-in buyer opens `/admin/users` in the browser
- **THEN** the page shows "Cần tài khoản Quản trị" and no user table
- **VERIFIED BY**: `apps/admin/src/app/admin/users/page.test.tsx` `non-admin sees 403`

#### Scenario: Users UI: Gateway refusal is shown as the same 403
- **WHEN** the principal carries `user.view` but the gateway answers `PermissionDenied`
- **THEN** the page renders "Không có quyền" and no table
- **VERIFIED BY**: `apps/admin/src/app/admin/users/page.test.tsx` `renders 403 when the gateway denies`

#### Scenario: Users UI: Expired session is sent to login
- **WHEN** the gateway answers `Unauthenticated` for a member with `user.view`
- **THEN** the page calls `redirectGuestToLogin("/admin/users", ...)`
- **VERIFIED BY**: `apps/admin/src/app/admin/users/page.test.tsx` `redirects on gateway unauthenticated`

#### Scenario: Users UI: Login guard test still passes
- **WHEN** the Q1 guard test scans `src/app` after this change
- **THEN** it reports zero bare `redirect("/login...")` calls
- **VERIFIED BY**: `apps/buyer/src/app/guards.test.ts` `no bare redirect to login`

#### Scenario: Users UI: The users page sends no referrer
- **WHEN** the page module's `metadata` is read
- **THEN** `metadata.referrer` equals `no-referrer`
- **VERIFIED BY**: `apps/admin/src/app/admin/users/page.test.tsx` `metadata sets no-referrer`

### Requirement: Admin finds users by login, name or id

The page SHALL call `AccountAdminService.ListUsers` once per render with `query` (trimmed and cut to at most 64 bytes in UTF-8 at a character boundary), `status` and `page.cursor` from the URL and `page.pageSize = 20`, SHALL keep the server order (newest first), and SHALL render exactly the columns Tên hiển thị, Đăng nhập, ID, Vai trò, Trạng thái, Lý do, Hết hạn lúc and Thao tác (`created_at` is not shown). `status_until` SHALL be shown as `YYYY-MM-DD HH:mm` in UTC+07:00. It SHALL render a "Trang sau" link only when the response `next_cursor` is non-empty, keeping every current filter. Values SHALL be rendered as text, never as HTML.

#### Scenario: Users UI: Rows show the user columns
- **WHEN** the gateway returns one user "An" with the masked login "••••••678", roles seller and buyer, status SUSPENDED, reason `fraud`, until 2026-10-20T10:00:00Z
- **THEN** the page renders one row with "An", "••••••678", the id, "seller, buyer", "Tạm khóa", "fraud" and "2026-10-20 17:00"
- **VERIFIED BY**: `apps/admin/src/features/admin/Users.test.tsx` `renders one row with status and local until`

#### Scenario: Users UI: Search is forwarded as typed fields
- **WHEN** an admin opens `/admin/users?query=an01&status=suspended&cursor=c2`
- **THEN** `ListUsers` receives `query = "an01"`, `status = USER_STATUS_SUSPENDED`, `page.cursor = "c2"` and `page.pageSize = 20`
- **VERIFIED BY**: `apps/admin/src/lib/gateway/users.test.ts` `forwards query, status, cursor and page size 20`

#### Scenario: Users UI: Oversized or unknown filter values are bounded
- **WHEN** the URL carries, in turn, a 300-character ASCII `query`, a `query` of 40 "ư" (2 bytes each in UTF-8), an array-valued `query`, and `status=banana`
- **THEN** the ASCII query is cut to 64 characters, the "ư" query is cut to 32 characters (64 bytes, no split character), the first array value is used, and the status filter is not sent
- **VERIFIED BY**: `apps/admin/src/features/admin/domain/userFilters.test.ts` `caps query at 64 UTF-8 bytes, takes first array value, drops unknown status`

#### Scenario: Users UI: Next page link carries cursor and filters
- **WHEN** the response has `next_cursor` "c3" and the URL has `query=an`
- **THEN** the "Trang sau" link href contains `cursor=c3` and `query=an`
- **VERIFIED BY**: `apps/admin/src/features/admin/Users.test.tsx` `next link keeps filters`

#### Scenario: Users UI: Last page has no next link
- **WHEN** the response `next_cursor` is empty
- **THEN** the page renders no "Trang sau" link
- **VERIFIED BY**: `apps/admin/src/features/admin/Users.test.tsx` `no next link on the last page`

#### Scenario: Users UI: Markup in a username is shown as text
- **WHEN** a returned display name is `<img src=x onerror=alert(1)>`
- **THEN** the cell contains that literal text and the rendered tree contains zero `img` elements
- **VERIFIED BY**: `apps/admin/src/features/admin/Users.test.tsx` `renders markup as text`

#### Scenario: Users UI: No matching user
- **WHEN** `ListUsers` returns zero users
- **THEN** the page shows "Không tìm thấy người dùng nào" and no table rows
- **VERIFIED BY**: `apps/admin/src/features/admin/Users.test.tsx` `shows the empty state`

#### Scenario: Users UI: Search by a principal that lost the admin scope is denied
- **WHEN** the cookie still carries `user.view` but the gateway answers `PermissionDenied` to a `ListUsers` search
- **THEN** the page renders "Không có quyền" and zero user rows
- **VERIFIED BY**: `apps/admin/src/app/admin/users/page.test.tsx` `renders 403 and no rows on a denied search`

#### Scenario: Users UI: Identity unavailable
- **WHEN** `ListUsers` fails with `Unavailable` or times out after 5 s
- **THEN** the page shows "Không tải được danh sách người dùng. Vui lòng thử lại sau." and keeps the search form usable
- **VERIFIED BY**: `apps/admin/src/lib/gateway/users.test.ts` `maps unavailable and timeout`

#### Scenario: Users UI: Admin finds a user by username in the browser
- **WHEN** an admin searches `/admin/users` for the phone number of a freshly registered buyer
- **THEN** the table shows that buyer with status "Hoạt động"
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/user_enforcement_ui.feature` `Users UI: Admin bans then reinstates a buyer`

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

### Requirement: Cockpit links to the users page for admins

The cockpit page SHALL show the link "Quản lý người dùng" to `/admin/users` only when it renders for an admin principal who holds `user.view`; a non-admin principal gets the 403 result and no link. Every other link from a page of the admin app to a user SHALL be drawn only with `user.view`.

#### Scenario: Users UI: Cockpit shows the users link
- **WHEN** an admin opens `/admin/cockpit`
- **THEN** the page contains one link "Quản lý người dùng" with href `/admin/users`
- **VERIFIED BY**: `apps/admin/src/features/admin/Cockpit.test.tsx` `shows the users link`

#### Scenario: Users UI: Non-admin cockpit visitor sees no users link
- **WHEN** a signed-in buyer opens `/admin/cockpit`
- **THEN** the page does not contain a "Quản lý người dùng" link and the 403 result is shown
- **VERIFIED BY**: `apps/admin/src/app/admin/cockpit/page.test.tsx` `non-admin sees no users link`

#### Scenario: Users UI: Cockpit without user.view draws no users link
- **WHEN** the cockpit is drawn for a principal without `user.view`
- **THEN** it has no link "Quản lý người dùng"
- **VERIFIED BY**: `apps/admin/src/features/admin/Cockpit.test.tsx` `draws no users link without user.view (Users UI: Cockpit without user.view draws no users link)`

### Requirement: The status form warns what a ban does to orders

While "Cấm" is chosen in the row action form, the form SHALL warn that every unshipped order of the seller will be cancelled,
that paid orders will be refunded, and that lifting the ban does not restore them. It SHALL show no warning for another status.

#### Scenario: Seller ban: The ban form warns about unshipped orders
- **WHEN** an admin chooses "Cấm" in the status form of a user, then "Tạm khóa", and later submits a ban
- **THEN** the form shows "Cấm sẽ hủy mọi đơn chưa giao của người bán này và hoàn tiền các đơn đã thanh toán. Bỏ cấm không khôi phục đơn đã hủy." as the description of the status field only while "Cấm" is chosen
- **AND** the warning does not stay after the form is submitted
- **VERIFIED BY**: `apps/admin/src/features/admin/Users.test.tsx` `warns that a ban cancels orders (Seller ban: The ban form warns about unshipped orders)`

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

### Requirement: The status form of a row opens on demand

Each row of the users page that may change a status SHALL show the button "Đổi trạng thái" and SHALL keep its status form folded until that button is used. The button SHALL tell assistive technology whether the form is open.

#### Scenario: Users UI: The status form of a row starts folded
- **WHEN** an admin opens the users page, then uses "Đổi trạng thái" on one row twice
- **THEN** no form is visible at first, the first use shows the form of that row only, and the second use folds it
- **VERIFIED BY**: `apps/admin/src/features/admin/Users.test.tsx` `folds the status form of each row until it is opened (Users UI: The status form of a row starts folded)`
