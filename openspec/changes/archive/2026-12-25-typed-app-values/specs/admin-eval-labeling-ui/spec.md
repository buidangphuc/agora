## MODIFIED Requirements

### Requirement: A forced password change comes before any page

When `AuthResult.must_change_password` is true after login, the app SHALL show a change-password step at `/change-password`
before any other page. The step SHALL ask for the old (one-time) password, a new password and its confirmation, and call
`ChangePassword` once for the caller's own user id. The new password SHALL follow identity's password policy (minimum
4 characters today, enforced by identity; the UI does not duplicate it) and SHALL differ from the old one. Identity errors
(policy violation, wrong old password) SHALL show as field errors on the new and old password fields respectively. While
the flag is true, opening `/label` or any other page SHALL redirect back to `/change-password`. After success the app
SHALL sign in again or refresh the session so the flag is false, and land on `/label` for a labeler.

#### Scenario: Eval admin UI: A first login requires a new password
- **WHEN** a labeler signs in and `AuthResult.must_change_password` is true
- **THEN** the UI shows the change-password step before any other page, calls `ChangePassword` once with the old and new password, and only then lands on `/label`
- **VERIFIED BY**: `apps/admin/src/features/auth/firstLoginPassword.test.tsx` `requires a new password before the labelling screen`

#### Scenario: Eval admin UI: A mismatched or reused password is refused before calling
- **WHEN** the labeler submits a new password that differs from its confirmation, or equals the old password
- **THEN** the form shows a field error and `ChangePassword` is called zero times
- **VERIFIED BY**: `apps/admin/src/features/auth/firstLoginPassword.test.tsx` `refuses mismatched or reused password`

#### Scenario: Eval admin UI: Identity errors show as field errors
- **WHEN** `ChangePassword` answers `InvalidArgument` for the password policy (new password of 3 characters), or `PermissionDenied` with the reason `CURRENT_PASSWORD_WRONG`
- **THEN** the form shows a field error on the new password field in the first case and on the old password field in the second, stays on the step, and the session remains restricted
- **VERIFIED BY**: `apps/admin/src/features/auth/firstLoginPassword.test.tsx` `shows identity errors as field errors`

#### Scenario: Eval admin UI: The labelling screen is unreachable before the change
- **WHEN** a session with `must_change_password` true opens `/label` or `/admin/listings`
- **THEN** the response redirects to `/change-password` and `NextTask` is called zero times
- **VERIFIED BY**: `apps/admin/src/features/auth/firstLoginPassword.test.tsx` `redirects /label back to the change-password step`

#### Scenario: Eval admin UI: A password of the minimum length is accepted
- **WHEN** the labeler submits a 4-character new password different from the old one and `ChangePassword` succeeds
- **THEN** `ChangePassword` was called once and the browser lands on `/label`
- **VERIFIED BY**: `apps/admin/src/features/auth/firstLoginPassword.test.tsx` `accepts a password of minimum length`

#### Scenario: Eval admin UI: A restricted session cannot change another user's password
- **WHEN** a restricted session submits the change-password action with a user id other than its own, or identity answers `PermissionDenied` without a reason
- **THEN** the action returns the forbidden result, the session stays restricted and the first case calls `ChangePassword` 0 times (the UI always sends the session's own user id)
- **VERIFIED BY**: `apps/admin/src/features/auth/firstLoginPassword.test.tsx` `never changes another user's password`
