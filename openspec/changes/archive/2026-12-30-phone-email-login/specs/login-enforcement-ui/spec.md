## MODIFIED Requirements

### Requirement: A suspended or banned user is told so at login and is not retried

`loginAction` SHALL map `PermissionDenied` from `AuthService.Login` to the fixed text "Tài khoản của bạn đã bị khóa. Vui lòng liên hệ bộ phận hỗ trợ." for both a suspended and a banned user, with no end time, and SHALL NOT show the server message for it. `Unauthenticated` and `InvalidArgument` SHALL keep the text "Số điện thoại, email hoặc mật khẩu không chính xác." and set no session cookie. `ResourceExhausted` SHALL show "Bạn thử sai nhiều lần, vui lòng đợi vài giây rồi thử lại." in the three apps. When `AuthService.RefreshSession` answers `PermissionDenied`, `src/middleware.ts` SHALL clear both the access and refresh cookies, as it does for `Unauthenticated`; for other failures it SHALL keep the refresh cookie.

#### Scenario: Users UI: Suspended user sees the fixed refusal
- **WHEN** `Login` answers `PermissionDenied` with the raw message "user suspended until 2026-10-20"
- **THEN** the form error is exactly "Tài khoản của bạn đã bị khóa. Vui lòng liên hệ bộ phận hỗ trợ.", contains no part of the raw message (no date), and no session cookie is set; a raw message "user banned" gives the same text
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `maps permission denied to the fixed refusal`

#### Scenario: Users UI: Wrong password keeps the credentials message
- **WHEN** `Login` answers `Unauthenticated`
- **THEN** the form error is "Số điện thoại, email hoặc mật khẩu không chính xác." and no session cookie is set
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `wrong password keeps the credentials message`

#### Scenario: Users UI: Other login failures are unchanged
- **WHEN** `Login` answers `Unavailable`
- **THEN** the form error starts with "Đăng nhập không thành công:" and no session cookie is set
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `other failures keep the generic message`

#### Scenario: Users UI: Refresh of a suspended user clears both cookies
- **WHEN** a request carries an expired access cookie and a refresh cookie and `RefreshSession` answers `PermissionDenied`
- **THEN** the response deletes both `session` and the refresh cookie, and the page renders as a guest
- **VERIFIED BY**: `apps/buyer/src/middleware.test.ts` `permission denied on refresh clears both cookies`

#### Scenario: Users UI: Transient refresh failure keeps the refresh cookie
- **WHEN** `RefreshSession` answers `Unavailable`
- **THEN** only the access cookie is deleted and the refresh cookie is kept for a retry
- **VERIFIED BY**: `apps/buyer/src/middleware.test.ts` `transient refresh failure keeps the refresh cookie`

#### Scenario: Users UI: Suspended buyer cannot log in
- **WHEN** an admin has suspended a fresh buyer and that buyer submits the correct password on `/login`
- **THEN** the page shows the fixed refusal text and the browser stays on `/login`
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `Users UI: Suspended user sees the fixed refusal - maps permission denied to the fixed refusal`, `apps/buyer/src/features/auth/forms.test.tsx` `shows wrong credentials in an alert and keeps the form on the page`, `contexts/identity/identity/internal/identity/enforcement_test.go` `TestLoginSuspendedPermissionDenied`, `contexts/identity/identity/internal/rpc/sdk_test.go` `TestLoginBannedKeepsLockedMessage`; `contexts/identity/identity/internal/rpc/auth_enforcement_test.go` `TestLoginRefusalLeaksNothing`

#### Scenario: Users UI: Reinstated user can log in again
- **WHEN** an admin has set a banned buyer back to "Hoạt động" and the buyer logs in with the correct password
- **THEN** the browser leaves `/login` and the header shows the signed-in state
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/user_enforcement_ui.feature` `Users UI: Admin bans then reinstates a buyer`

#### Scenario: Users UI: Wrong password for a suspended buyer shows the credentials message
- **WHEN** a suspended buyer submits a wrong password on `/login`
- **THEN** the page shows "Số điện thoại, email hoặc mật khẩu không chính xác." and not the refusal text
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/enforcement_test.go` `TestLoginWrongPasswordNoStatusOracle`; `apps/buyer/src/features/auth/actions.test.ts` `maps Unauthenticated to an invalid-credentials error`

#### Scenario: Users UI: A blocked login asks to wait
- **WHEN** `Login` answers `ResourceExhausted` in the buyer, the seller and the admin app
- **THEN** the form error is "Bạn thử sai nhiều lần, vui lòng đợi vài giây rồi thử lại." and no session cookie is set
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `a blocked login asks to wait`, `apps/seller/src/features/auth/actions.test.ts` `a blocked login asks to wait`, `apps/admin/src/features/auth/actions.test.ts` `a blocked login asks to wait`
