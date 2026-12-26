## MODIFIED Requirements

### Requirement: Admins create labeler accounts

`/admin/eval/labelers` SHALL be admin-only and SHALL offer a form with a single field, the phone number or email address, for
`AccountAdminService.CreateLabeler`. A value that is neither is
refused before calling with a field error. An `InvalidArgument` from the gateway shows the same field error, `AlreadyExists`
shows "Tài khoản đã tồn tại", and `Unavailable` (audit down) shows a retry message and no password. On success it SHALL show the identifier and the returned one-time password exactly once,
in the action result only, with a copy button and a notice that it will not be shown again. The password SHALL NOT appear
in a URL, cookie, localStorage, sessionStorage, log line or cached page, and a reload or navigation SHALL NOT show it
again. A duplicate identifier SHALL show "Tài khoản đã tồn tại". The form SHALL have no terms or consent step.

#### Scenario: Eval admin UI: A labeler account is created
- **WHEN** an admin submits a valid email address
- **THEN** `CreateLabeler` is called once with only that address and the page shows the address, the one-time password and a copy button
- **VERIFIED BY**: `apps/admin/src/features/eval/labelerActions.test.ts` `creates a labeler`

#### Scenario: Eval admin UI: The one-time password is shown once
- **WHEN** the admin reloads or leaves and re-opens `/admin/eval/labelers` after creating an account
- **THEN** the password is absent from the page, the response headers, the URL, cookies and browser storage
- **VERIFIED BY**: `apps/admin/src/features/eval/labelerActions.test.ts` `does not persist the one-time password`

#### Scenario: Eval admin UI: A duplicate username is rejected
- **WHEN** `CreateLabeler` answers `AlreadyExists`
- **THEN** the form shows "Tài khoản đã tồn tại" and no password
- **VERIFIED BY**: `apps/admin/src/features/eval/labelerActions.test.ts` `rejects a duplicate identifier`

#### Scenario: Eval admin UI: An invalid username is refused
- **WHEN** the admin submits an empty or whitespace-only value, "ab", "labeler.one" or "Bad Name!"
- **THEN** the form shows a field error for each and `CreateLabeler` is called zero times
- **VERIFIED BY**: `apps/admin/src/features/eval/labelerActions.test.ts` `refuses an invalid identifier`

#### Scenario: Eval admin UI: Username length boundaries are accepted
- **WHEN** the admin submits a phone number and an email address
- **THEN** `CreateLabeler` is called once for each with exactly that value
- **VERIFIED BY**: `apps/admin/src/features/eval/labelerActions.test.ts` `accepts a phone number and an email address`

#### Scenario: Eval admin UI: A gateway field error or outage is shown without a password
- **WHEN** `CreateLabeler` answers `InvalidArgument` naming `identifier`, or `Unavailable`
- **THEN** the first shows a field error on the identifier and the second shows a retry message; neither shows a password
- **VERIFIED BY**: `apps/admin/src/features/eval/labelerActions.test.ts` `maps invalid argument and unavailable`

#### Scenario: Eval admin UI: A labeler cannot create labelers
- **WHEN** a labeler or a buyer opens `/admin/eval/labelers`
- **THEN** the forbidden view is rendered and `CreateLabeler` is called zero times
- **VERIFIED BY**: `apps/admin/src/app/admin/eval/labelers/page.test.tsx` `refuses non-admin accounts`

#### Scenario: Eval admin UI: The one-time password is absent from browser state in the browser
- **WHEN** in a real browser an admin creates a labeler, reads the one-time password, then reloads the page
- **THEN** the password string appears in none of the URL, cookies, localStorage, sessionStorage or the reloaded page text
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/admin_eval_labeling_ui.feature` `Eval admin UI: An admin creates a labeler who can sign in`

#### Scenario: Eval admin UI: Admin creates a labeler who can then sign in
- **WHEN** an admin creates a labeler in the browser, and that labeler signs in with the shown one-time password and sets a new password
- **THEN** the labeler lands on `/label`
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/admin_eval_labeling_ui.feature` `Eval admin UI: An admin creates a labeler who can sign in`
