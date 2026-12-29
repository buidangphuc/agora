## MODIFIED Requirements

### Requirement: The Khiếu nại tab is admin-only

`/admin/cases?tab=disputes` SHALL redirect to `/login` (through `redirectGuestToLogin`) when there is no principal or token, SHALL render the 403 `Result` titled "Cần tài khoản Quản trị" when the principal lacks `dispute.view`, and SHALL call neither `ListDisputes` nor `GetDispute` in either case. A gateway `PermissionDenied` SHALL render the same 403 and `Unauthenticated` SHALL redirect to `/login`.

#### Scenario: Anonymous visitor on the dispute tab is redirected to login
- **WHEN** a request with no session opens `/admin/cases?tab=disputes`
- **THEN** the page redirects to `/login` and `ListDisputes` is called zero times
- **VERIFIED BY**: `apps/admin/src/app/admin/cases/page.test.tsx` `redirects an anonymous visitor on the disputes tab`

#### Scenario: Non-admin sees the 403 result on the dispute tab
- **WHEN** a signed-in buyer without `dispute.view` opens `/admin/cases?tab=disputes`
- **THEN** the page renders status 403 with "Cần tài khoản Quản trị" and `ListDisputes` is called zero times
- **VERIFIED BY**: `apps/admin/src/app/admin/cases/page.test.tsx` `renders 403 on the disputes tab for a non-admin`

#### Scenario: Gateway refusal and expired session
- **WHEN** the principal has `dispute.view` and `ListDisputes` answers `PermissionDenied`, then `Unauthenticated`
- **THEN** the first render shows the 403 result and no rows, the second redirects to `/login`
- **VERIFIED BY**: `apps/admin/src/app/admin/cases/page.test.tsx` `maps gateway PermissionDenied and Unauthenticated on the disputes tab`

#### Scenario: A buyer opening the tab in the browser is refused
- **WHEN** a signed-in buyer opens `/admin/cases?tab=disputes` in the browser
- **THEN** the page shows "Cần tài khoản Quản trị" and no dispute list
- **VERIFIED BY**: `apps/admin/src/app/admin/cases/page.test.tsx` `renders 403 on the disputes tab for a non-admin`
