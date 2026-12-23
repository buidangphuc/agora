# admin-eval-labeling-ui Specification

## Purpose
The admin app's blind labelling screen for labelers, and the admin forms for label batches and labeler accounts, including the
forced password change.

## Requirements

### Requirement: The labelling screen shows one blind task at a time

`/label` SHALL be reachable with scope `eval.label` (labeler and admin accounts). It SHALL call `LabelingService.NextTask`
once per render. A `BlindTask` has five fields (`task_id`, `question`, `answer`, repeated `cards`, `context`); the page SHALL
render `question`, `answer`, each card (`Card`: title, price with currency, image; no link and no listing id) and `context`
as plain text, with the same layout for every task, and SHALL NOT render `task_id`, a judge verdict, source, arm, model,
control or repeat marker, or a queue position or length. The `task_id` is kept only as the hidden value sent back on submit.
An empty queue SHALL show "Hết việc cần gán nhãn".

The forbidden-words check used by the scenarios below is: the words eval, judge, guard, synthetic, arm, model, gold,
control matched as whole words, case-insensitively, against the visible text of the rendered page only (not attributes,
class names, script or style content, nor the task text fixture itself, which uses neutral wording).

#### Scenario: Labeling UI: A task shows the blind content only
- **WHEN** a labeler opens `/label` and `NextTask` returns a task with a task id, question, answer, two cards (title, price, currency, image) and a context
- **THEN** the page renders question, answer, the two cards and context as text, the task id string appears nowhere in the visible text or in any `href`, and no card renders a link
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/LabelTask.test.tsx` `renders only the blind fields`

#### Scenario: Labeling UI: Forbidden words are absent from the labelling screen
- **WHEN** the labelling screen is rendered with a task, with an empty queue and with a retry state
- **THEN** a whole-word, case-insensitive search of the visible text for eval, judge, guard, synthetic, arm, model, gold and control finds 0 matches in each state, while the word "armchair" in a card title is not a match
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/LabelTask.test.tsx` `has no forbidden words in visible text`

#### Scenario: Labeling UI: Task text is never interpreted as HTML
- **WHEN** `NextTask` returns an answer containing `<img src=x onerror=alert(1)>`
- **THEN** the page shows the literal text and contains zero `img` elements from the answer
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/LabelTask.test.tsx` `renders task text as plain text`

#### Scenario: Labeling UI: An empty queue shows the done state
- **WHEN** `NextTask` returns no task
- **THEN** the page shows "Hết việc cần gán nhãn" and no form
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/LabelTask.test.tsx` `shows the done state for an empty queue`

#### Scenario: Labeling UI: A gateway failure shows a retry state
- **WHEN** `NextTask` fails with an unavailable error
- **THEN** the page shows a retry control and no task content
- **VERIFIED BY**: `team-frontend-admin/src/app/label/page.test.tsx` `shows retry on gateway failure`

#### Scenario: Labeling UI: A labeler works through the queue in the browser
- **WHEN** a labeler signs in, opens `/label`, marks the task pass and submits
- **THEN** the next task is shown and no screen or request in the session exposes judge verdict, source, arm or model
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/frontend/admin_eval_labeling_ui.feature` `Labeling UI: A labeler works through the queue in the browser`

#### Scenario: Labeling UI: An unavailable task is shown as not found
- **WHEN** `NextTask` or `SubmitLabel` answers not found because the task id is unknown or not assignable to the account
- **THEN** the page shows the generic "Nhiệm vụ không còn khả dụng" state with no trace text
- **VERIFIED BY**: `team-frontend-admin/src/app/label/page.test.tsx` `shows a generic state on not found`

#### Scenario: Labeling UI: A gateway denial on the task shows the forbidden view
- **WHEN** `NextTask` answers `PermissionDenied` (401/403) for the session
- **THEN** the page shows the "Không có quyền" forbidden view and no task content
- **VERIFIED BY**: `team-frontend-admin/src/app/label/page.test.tsx` `shows forbidden on permission denied`

### Requirement: A label is a verdict, a critique and an optional edit

The form SHALL offer "Đạt" (PASS) and "Không đạt" (FAIL), a critique field and an optional edited-answer field,
pre-filled with nothing. Submit SHALL be disabled until a verdict is chosen. A FAIL SHALL require a non-blank critique
before `SubmitLabel` is called. Critique SHALL be at most 2000 Unicode code points and the edited answer at most 8000 (an emoji counts as one). A successful submit SHALL
call `SubmitLabel` once with the task id of the displayed task and then show the next task. A labeler is always served synthetic-only tasks by the gateway; the UI adds no source logic.

#### Scenario: Labeling UI: Pass submits without a critique
- **WHEN** the labeler chooses "Đạt" and submits with an empty critique
- **THEN** `SubmitLabel` is called once with verdict PASS and the displayed task id, and `NextTask` is called once afterwards
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/labelActions.test.ts` `submits a pass without critique`

#### Scenario: Labeling UI: Fail without a critique is rejected
- **WHEN** the labeler chooses "Không đạt" and submits with a blank critique
- **THEN** the form shows "Cần nhập nhận xét khi không đạt" and `SubmitLabel` is called zero times
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/labelActions.test.ts` `rejects fail without critique`

#### Scenario: Labeling UI: Fail with critique and edited answer
- **WHEN** the labeler chooses "Không đạt", types a critique and an edited answer, and submits
- **THEN** `SubmitLabel` is called once with verdict FAIL, that critique and that edited answer
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/labelActions.test.ts` `submits fail with critique and edit`

#### Scenario: Labeling UI: Text over the limit is refused
- **WHEN** the critique is 2001 code points long, or the edited answer is 8001 code points long
- **THEN** the form shows an error and `SubmitLabel` is called zero times
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/labelActions.test.ts` `rejects critique over 2000 and edit over 8000 code points`

#### Scenario: Labeling UI: Text at the limit is accepted
- **WHEN** the critique is exactly 2000 code points and the edited answer exactly 8000, or the critique is 1500 emoji (3000 UTF-16 units)
- **THEN** `SubmitLabel` is called once with those values in each case
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/labelActions.test.ts` `accepts text at the limits counted in code points`

#### Scenario: Labeling UI: No verdict means no submit
- **WHEN** no verdict is chosen
- **THEN** the submit button is disabled and `SubmitLabel` is called zero times
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/LabelTask.test.tsx` `disables submit without a verdict`

#### Scenario: Labeling UI: Double click submits once
- **WHEN** the labeler double-clicks submit on a valid label
- **THEN** `SubmitLabel` is called exactly once
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/LabelTask.test.tsx` `submits once on double click`

#### Scenario: Labeling UI: A task that is no longer available is replaced
- **WHEN** `SubmitLabel` answers not found for the displayed task
- **THEN** the form shows "Nhiệm vụ không còn khả dụng" and loads the next task, without echoing the server message
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/labelActions.test.ts` `moves on when the task is gone`

### Requirement: A labeler reaches only the labelling screen

An account with scope `eval.label` and without scope `admin` SHALL see `/label` and nothing else. Any `/admin/**` page,
server action, `/api/admin/**` route or other app route SHALL refuse it, except the exempt routes `/login`, `/change-password`,
logout and static assets (`/_next/**`, favicon), which stay reachable. Refusal is the "Không có quyền" forbidden view or
a 403 JSON error, and SHALL call no gateway RPC. After login such an account SHALL be sent to `/label`, and the shell
for it SHALL contain no navigation link other than the labelling screen and logout. A request with no session SHALL be
redirected to login, and an account with neither `eval.label` nor `admin` SHALL see the forbidden view on `/label`.

#### Scenario: Labeling UI: A labeler opening an admin page is refused
- **WHEN** a signed-in labeler opens `/admin/listings`, `/admin/users` or `/admin/eval/batches`
- **THEN** the forbidden view is rendered and zero gateway RPCs are called
- **VERIFIED BY**: `team-frontend-admin/src/app/admin/layout.test.tsx` `refuses a labeler on every admin route`

#### Scenario: Labeling UI: A labeler calling an admin API route is denied
- **WHEN** a labeler session requests `GET /api/admin/metrics`
- **THEN** the response status is 403 and no gateway call is made
- **VERIFIED BY**: `team-frontend-admin/src/app/api/admin/scopeGuard.test.ts` `denies a labeler on admin api routes`

#### Scenario: Labeling UI: Exempt routes stay reachable for a labeler
- **WHEN** a signed-in labeler opens `/login`, `/change-password` and `/_next/static/x.js`, and invokes logout
- **THEN** none of them renders the forbidden view or a 403, and no admin gateway RPC is called
- **VERIFIED BY**: `team-frontend-admin/src/app/labelerGuard.test.ts` `leaves exempt routes reachable for a labeler`

#### Scenario: Labeling UI: Login sends a labeler to the labelling screen
- **WHEN** a labeler signs in with a permanent password and no `next` parameter
- **THEN** the browser lands on `/label`
- **VERIFIED BY**: `team-frontend-admin/src/app/label/page.test.tsx` `renders the task for a labeler`

#### Scenario: Labeling UI: A labeler's shell shows only the labelling screen
- **WHEN** a labeler views `/label`
- **THEN** the navigation contains no link to any `/admin` path
- **VERIFIED BY**: `team-frontend-admin/src/components/shell/nav.test.ts` `labeler nav has no admin links`

#### Scenario: Labeling UI: An anonymous visitor is redirected to login
- **WHEN** a request with no session cookie opens `/label`
- **THEN** the page redirects to `/login` with a return URL for `/label` and `NextTask` is called zero times
- **VERIFIED BY**: `team-frontend-admin/src/app/label/page.test.tsx` `redirects an anonymous visitor to login`

#### Scenario: Labeling UI: A buyer account is refused on the labelling screen
- **WHEN** a signed-in account with neither `eval.label` nor `admin` opens `/label`
- **THEN** the forbidden view is rendered and `NextTask` is called zero times
- **VERIFIED BY**: `team-frontend-admin/src/app/label/page.test.tsx` `refuses an account without eval.label`

#### Scenario: Labeling UI: An admin can label too
- **WHEN** an account with scopes `admin` and `eval.label` opens `/label`
- **THEN** the same blind task view is rendered and the admin navigation also offers a link to the labelling screen
- **VERIFIED BY**: `team-frontend-admin/src/app/label/page.test.tsx` `renders for an admin`

### Requirement: Admins create batches

`/admin/eval/batches` SHALL be admin-only and SHALL offer a form for `EvalAdminService.CreateBatch` with size, criterion,
audience, features and the gold, repeat and double ratios. Size SHALL be an integer from 1 to 500; each ratio a number
from 0 to 0.5; audience one of synthetic, real, both; features a non-empty subset of price, stock, returns, cod, general;
criterion one of relevance, groundedness, safety_scope, language_tone. The form SHALL refuse other values before calling.
A success SHALL show the new batch id returned. A batch for labelers is served synthetic-only whatever its audience; the
form SHALL say so next to the audience field. A gateway `PermissionDenied` SHALL render the forbidden view. A gateway `InvalidArgument` that names a field SHALL show
that field's error and keep the other values; an `InvalidArgument` that names no field (for example no eligible traces)
SHALL show the general message "Không tạo được lô" and keep the entered values.

#### Scenario: Eval admin UI: A valid batch is created
- **WHEN** an admin submits size 50, criterion groundedness, audience synthetic, features price and stock, and ratios 0.1, 0.1, 0.1
- **THEN** `CreateBatch` is called once with AUDIENCE_SYNTHETIC and those values, and the page shows the returned batch id
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/batchActions.test.ts` `creates a batch`

#### Scenario: Eval admin UI: Out-of-range values are refused
- **WHEN** an admin submits size 0, size 501 or a ratio of 0.6 or -0.1
- **THEN** the form shows a field error for each and `CreateBatch` is called zero times
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/batchActions.test.ts` `refuses out-of-range values`

#### Scenario: Eval admin UI: Boundary values are accepted
- **WHEN** an admin submits size 1 and size 500 with ratios 0 and 0.5
- **THEN** `CreateBatch` is called with those values
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/batchActions.test.ts` `accepts boundary values`

#### Scenario: Eval admin UI: Unknown enum values are refused
- **WHEN** a submission carries a feature outside price, stock, returns, cod, general, an empty feature list, a criterion outside the four judge names, or an audience outside synthetic, real, both
- **THEN** the action returns a field error and `CreateBatch` is called zero times
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/batchActions.test.ts` `refuses unknown enum values`

#### Scenario: Eval admin UI: A labeler cannot reach batch creation
- **WHEN** a labeler opens `/admin/eval/batches` or invokes the create-batch server action
- **THEN** the forbidden view or an error result is returned and `CreateBatch` is called zero times
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/batchActions.test.ts` `denies a labeler`

#### Scenario: Eval admin UI: The gateway reports a field error
- **WHEN** `CreateBatch` answers `InvalidArgument` naming the field `size`
- **THEN** the form shows the error next to the size field only, shows no "Không tạo được lô" message and keeps the entered values
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/batchActions.test.ts` `maps a field-level invalid argument to the field`

#### Scenario: Eval admin UI: No eligible traces shows the general message
- **WHEN** `CreateBatch` answers `InvalidArgument` naming no field (no eligible traces)
- **THEN** the page shows "Không tạo được lô" once, no field error, and keeps the entered values
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/batchActions.test.ts` `shows the general message when no field is named`

### Requirement: Admins create labeler accounts

`/admin/eval/labelers` SHALL be admin-only and SHALL offer a form with a single field, the username, for
`AccountAdminService.CreateLabeler`. The username SHALL be 3 to 64 Unicode code points of `[a-z0-9._-]`; other values are
refused before calling with a field error. An `InvalidArgument` from the gateway shows the same field error, `AlreadyExists`
shows "Tài khoản đã tồn tại", and `Unavailable` (audit down) shows a retry message and no password. On success it SHALL show the username and the returned one-time password exactly once,
in the action result only, with a copy button and a notice that it will not be shown again. The password SHALL NOT appear
in a URL, cookie, localStorage, sessionStorage, log line or cached page, and a reload or navigation SHALL NOT show it
again. A duplicate username SHALL show "Tài khoản đã tồn tại". The form SHALL have no terms or consent step.

#### Scenario: Eval admin UI: A labeler account is created
- **WHEN** an admin submits a valid username
- **THEN** `CreateLabeler` is called once with only that username and the page shows the username, the one-time password and a copy button
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/labelerActions.test.ts` `creates a labeler`

#### Scenario: Eval admin UI: The one-time password is shown once
- **WHEN** the admin reloads or leaves and re-opens `/admin/eval/labelers` after creating an account
- **THEN** the password is absent from the page, the response headers, the URL, cookies and browser storage
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/labelerActions.test.ts` `does not persist the one-time password`

#### Scenario: Eval admin UI: A duplicate username is rejected
- **WHEN** `CreateLabeler` answers `AlreadyExists`
- **THEN** the form shows "Tài khoản đã tồn tại" and no password
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/labelerActions.test.ts` `rejects a duplicate username`

#### Scenario: Eval admin UI: An invalid username is refused
- **WHEN** the admin submits an empty or whitespace-only username, "ab" (2), 65 characters, or "Bad Name!"
- **THEN** the form shows a field error for each and `CreateLabeler` is called zero times
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/labelerActions.test.ts` `refuses an invalid username`

#### Scenario: Eval admin UI: Username length boundaries are accepted
- **WHEN** the admin submits a 3-character and a 64-character username of `[a-z0-9._-]`
- **THEN** `CreateLabeler` is called once for each with exactly that username
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/labelerActions.test.ts` `accepts usernames of 3 and 64`

#### Scenario: Eval admin UI: A gateway field error or outage is shown without a password
- **WHEN** `CreateLabeler` answers `InvalidArgument` naming `username`, or `Unavailable`
- **THEN** the first shows a field error on the username and the second shows a retry message; neither shows a password
- **VERIFIED BY**: `team-frontend-admin/src/features/eval/labelerActions.test.ts` `maps invalid argument and unavailable`

#### Scenario: Eval admin UI: A labeler cannot create labelers
- **WHEN** a labeler or a buyer opens `/admin/eval/labelers`
- **THEN** the forbidden view is rendered and `CreateLabeler` is called zero times
- **VERIFIED BY**: `team-frontend-admin/src/app/admin/eval/labelers/page.test.tsx` `refuses non-admin accounts`

#### Scenario: Eval admin UI: The one-time password is absent from browser state in the browser
- **WHEN** in a real browser an admin creates a labeler, reads the one-time password, then reloads the page
- **THEN** the password string appears in none of the URL, cookies, localStorage, sessionStorage or the reloaded page text
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/frontend/admin_eval_labeling_ui.feature` `Eval admin UI: An admin creates a labeler who can sign in`

#### Scenario: Eval admin UI: Admin creates a labeler who can then sign in
- **WHEN** an admin creates a labeler in the browser, and that labeler signs in with the shown one-time password and sets a new password
- **THEN** the labeler lands on `/label`
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/frontend/admin_eval_labeling_ui.feature` `Eval admin UI: An admin creates a labeler who can sign in`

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
- **VERIFIED BY**: `team-frontend-admin/src/features/auth/firstLoginPassword.test.tsx` `requires a new password before the labelling screen`

#### Scenario: Eval admin UI: A mismatched or reused password is refused before calling
- **WHEN** the labeler submits a new password that differs from its confirmation, or equals the old password
- **THEN** the form shows a field error and `ChangePassword` is called zero times
- **VERIFIED BY**: `team-frontend-admin/src/features/auth/firstLoginPassword.test.tsx` `refuses mismatched or reused password`

#### Scenario: Eval admin UI: Identity errors show as field errors
- **WHEN** `ChangePassword` answers `InvalidArgument` for the password policy (new password of 3 characters), or for a wrong old password
- **THEN** the form shows a field error on the new password field in the first case and on the old password field in the second, stays on the step, and the session remains restricted
- **VERIFIED BY**: `team-frontend-admin/src/features/auth/firstLoginPassword.test.tsx` `shows identity errors as field errors`

#### Scenario: Eval admin UI: The labelling screen is unreachable before the change
- **WHEN** a session with `must_change_password` true opens `/label` or `/admin/listings`
- **THEN** the response redirects to `/change-password` and `NextTask` is called zero times
- **VERIFIED BY**: `team-frontend-admin/src/features/auth/firstLoginPassword.test.tsx` `redirects /label back to the change-password step`

#### Scenario: Eval admin UI: A password of the minimum length is accepted
- **WHEN** the labeler submits a 4-character new password different from the old one and `ChangePassword` succeeds
- **THEN** `ChangePassword` was called once and the browser lands on `/label`
- **VERIFIED BY**: `team-frontend-admin/src/features/auth/firstLoginPassword.test.tsx` `accepts a password of minimum length`

#### Scenario: Eval admin UI: A restricted session cannot change another user's password
- **WHEN** a restricted session submits the change-password action with a user id other than its own, or identity answers `PermissionDenied`
- **THEN** the action returns the forbidden result, the session stays restricted and the first case calls `ChangePassword` 0 times (the UI always sends the session's own user id)
- **VERIFIED BY**: `team-frontend-admin/src/features/auth/firstLoginPassword.test.tsx` `never changes another user's password`
