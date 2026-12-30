## MODIFIED Requirements

### Requirement: The audit page is admin-only

`/admin/audit` SHALL redirect to `/login` when there is no session principal or token, SHALL render the same `Result status="403"` titled "Không có quyền" as `/admin/cockpit` when the principal lacks the permission `audit.view`, and SHALL NOT call the gateway in either case. When the gateway answers `PermissionDenied` the page SHALL render the same 403 result, and when it answers `Unauthenticated` the page SHALL redirect to `/login`.

#### Scenario: Anonymous visitor is redirected to login
- **WHEN** a request with no session cookie opens `/admin/audit`
- **THEN** the page redirects to `/login` and `QueryAuditLog` is called zero times
- **VERIFIED BY**: `apps/admin/src/app/admin/audit/page.test.tsx` `redirects an anonymous visitor to login`

#### Scenario: Anonymous browser visit
- **WHEN** a visitor with no session opens `/admin/audit` in the browser
- **THEN** the browser lands on `/login`
- **VERIFIED BY**: `apps/admin/src/app/admin/audit/page.test.tsx` `redirects an anonymous visitor to login`

#### Scenario: Non-admin sees the 403 result
- **WHEN** a signed-in buyer without the permission `audit.view` opens `/admin/audit`
- **THEN** the page renders status 403 with the title "Không có quyền" and a "Quay lại trang chủ" link, and `QueryAuditLog` is called zero times
- **VERIFIED BY**: `apps/admin/src/app/admin/audit/page.test.tsx` `renders 403 for a non-admin`

#### Scenario: Gateway refusal is shown as the same 403
- **WHEN** the principal carries the permission `audit.view` but the gateway answers `PermissionDenied`
- **THEN** the page renders the 403 result with the sub-text "Gateway từ chối quyền này cho phiên đăng nhập hiện tại." and no table
- **VERIFIED BY**: `apps/admin/src/app/admin/audit/page.test.tsx` `renders 403 when the gateway denies`

#### Scenario: Expired session is sent to login
- **WHEN** the gateway answers `Unauthenticated` for an admin principal
- **THEN** the page redirects to `/login`
- **VERIFIED BY**: `apps/admin/src/app/admin/audit/page.test.tsx` `redirects on gateway unauthenticated`

#### Scenario: A buyer opening the page in the browser is refused
- **WHEN** a signed-in buyer opens `/admin/audit` in the browser
- **THEN** the page shows "Không có quyền" and no audit table
- **VERIFIED BY**: `apps/admin/src/app/admin/audit/page.test.tsx` `renders 403 for a non-admin`

### Requirement: The cockpit links to the audit page

The cockpit page SHALL show a link "Nhật ký kiểm toán" to `/admin/audit` only for a holder of `audit.view`.

#### Scenario: Cockpit shows the audit link
- **WHEN** a member with `insight.view` and `audit.view` opens `/admin/cockpit`
- **THEN** the page contains a link named "Nhật ký kiểm toán" whose href is `/admin/audit`
- **VERIFIED BY**: `apps/admin/src/features/admin/Cockpit.test.tsx` `links to the audit log`

#### Scenario: Following the cockpit link
- **WHEN** an admin clicks "Nhật ký kiểm toán" on the cockpit
- **THEN** the browser lands on `/admin/audit` showing the heading "Nhật ký kiểm toán"
- **VERIFIED BY**: `apps/admin/src/features/admin/Cockpit.test.tsx` `links to the audit log`; `apps/admin/src/app/admin/audit/page.test.tsx` `queries once with parsed filters and cursor and renders rows`

#### Scenario: Non-admin cockpit visitor sees no audit link
- **WHEN** a signed-in buyer without the permission `insight.view` opens `/admin/cockpit`
- **THEN** the page renders the 403 result and contains no link to `/admin/audit`
- **VERIFIED BY**: `apps/admin/src/app/admin/cockpit/page.test.tsx` `403 has no audit link`
