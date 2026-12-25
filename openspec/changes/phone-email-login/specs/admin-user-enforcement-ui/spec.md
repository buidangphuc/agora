## RENAMED Requirements

- FROM: `### Requirement: Admin finds users by username or id`
- TO: `### Requirement: Admin finds users by login, name or id`

## MODIFIED Requirements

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
- **WHEN** the cookie still carries the `admin` scope but the gateway answers `PermissionDenied` to a `ListUsers` search
- **THEN** the page renders the 403 result and zero user rows
- **VERIFIED BY**: `apps/admin/src/app/admin/users/page.test.tsx` `renders 403 and no rows on a denied search`

#### Scenario: Users UI: Identity unavailable
- **WHEN** `ListUsers` fails with `Unavailable` or times out after 5 s
- **THEN** the page shows "Không tải được danh sách người dùng. Vui lòng thử lại sau." and keeps the search form usable
- **VERIFIED BY**: `apps/admin/src/lib/gateway/users.test.ts` `maps unavailable and timeout`

#### Scenario: Users UI: Admin finds a user by username in the browser
- **WHEN** an admin searches `/admin/users` for the phone number of a freshly registered buyer
- **THEN** the table shows that buyer with status "Hoạt động"
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/user_enforcement_ui.feature` `Users UI: Admin bans then reinstates a buyer`
