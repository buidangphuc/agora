## ADDED Requirements

### Requirement: Buyers see their phone number and edit their display name
`/register` SHALL offer an optional display name. `/account/security` SHALL show the phone number of the account and a form with the display name, saved through a Server Action that calls `UpdateMyProfile`. The page SHALL say that other people see the name on reviews and in chat.

#### Scenario: Display name: The buyer edits the name on the account page
- **WHEN** a buyer opens `/account/security`, saves a name, and then one that is refused
- **THEN** the form shows the stored name and the phone number, reports the success, and shows the refusal at the field with the typed value kept
- **VERIFIED BY**: `apps/buyer/src/features/account/ProfileBlock.test.tsx` `saves the display name and reports a refusal at the field`

#### Scenario: Display name: Sign-up works with and without a name
- **WHEN** a visitor signs up with a display name and another one without
- **THEN** `Register` receives the trimmed name in the first case and an empty one in the second
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `register sends the phone number and the optional display name`

## MODIFIED Requirements

### Requirement: Login and register use validated FormItems with an inline error Alert

`/login` and `/register` SHALL render a centred `Card` containing one `FormItem` per field (label bound to
the control, `required` mark, `help` text), preserving the control `name`s `identifier`, `password` and (register)
`phone`, `displayName`, `email` and `role`. The login SHALL ask for a phone number or an email address, and no screen SHALL ask for or show a username. The submit `Button` SHALL show `isLoading` and be disabled while the action is pending. Failures SHALL
render an `Alert type="error"` with `role="alert"` above the submit button; success redirects as today.

#### Scenario: Required fields are validated before submit

- **WHEN** a visitor submits `/login` with an empty identifier
- **THEN** no request is sent, the identifier `FormItem` shows help text and `aria-invalid="true"`, and focus
  moves to the identifier input
- **VERIFIED BY**: `apps/buyer/src/features/auth/forms.test.tsx` `blocks an empty identifier, shows help, marks it invalid and focuses it`

#### Scenario: Pending submit is visible and inert

- **WHEN** a visitor submits valid credentials
- **THEN** the submit button shows a spinner, has `aria-busy="true"`, keeps its width, and a second click does
  not send a second request
- **VERIFIED BY**: `apps/buyer/src/features/auth/forms.test.tsx` `is pending, busy and inert while the action runs`; `packages/web/ui/src/adapters/Button.test.tsx` `a loading submit button does not submit its form`; `packages/web/ui/src/adapters/Button.test.tsx` `a loading button shows a spinner, keeps its label and blocks clicks`; `packages/web/ui/src/ui.test.tsx` `keeps the label in layout under the spinner so the width does not change`

#### Scenario: Wrong credentials show an inline error

- **WHEN** the gateway rejects the credentials
- **THEN** an error `Alert` with `role="alert"` reading "Số điện thoại, email hoặc mật khẩu không chính xác." is
  shown, the typed identifier is kept, the password is cleared, and the user remains on `/login`
- **VERIFIED BY**: `apps/buyer/src/features/auth/forms.test.tsx` `keeps the typed identifier and clears the password after a failure`, `apps/buyer/src/features/auth/actions.test.ts` `maps Unauthenticated to an invalid-credentials error`

#### Scenario: Register enforces the minimum lengths

- **WHEN** a visitor enters an invalid phone number, a 3-character password or a password over 72 bytes on `/register`
- **THEN** the matching `FormItem` shows its own help text and the form is not submitted
- **VERIFIED BY**: `apps/buyer/src/features/auth/forms.test.tsx` `enforces the minimum lengths before submit`

### Requirement: Buyers replace a forgotten password through a mailed link

The login pages of the buyer and the seller app SHALL link to `/forgot-password` of the buyer app, which asks for the phone number or email address and shows the same confirmation for every account. A call that is refused or fails SHALL show one error that does not depend on the account. The mailed link SHALL open `/reset-password`, which SHALL read the token from the URL fragment, remove the fragment before anything else runs, and post it with the new password. A password under 4 characters or over 72 bytes SHALL show a message at the field and send nothing. A successful reset SHALL lead to the login page without signing in.

#### Scenario: Password reset: A buyer sets a new password from the mailed link
- **WHEN** a buyer with a confirmed address, two sessions and an unused hand-off code asks for a link in the browser, opens it and sets a new password
- **THEN** the address bar holds no token, the login page is open without a session, both sessions are refused at refresh and at the gateway, the hand-off code and the old password are refused, the new password signs in, and the link is refused the second time
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/password_reset_ui.feature` `Password reset: A buyer sets a new password from the mailed link`, `apps/buyer/src/app/(shop)/reset-password/ResetPasswordForm.test.tsx` `removes the token from the address and goes to the login page after the reset`, `apps/buyer/src/features/auth/forms.test.tsx` `links to the page that asks for a reset link`

#### Scenario: Password reset: The request screen shows one confirmation
- **WHEN** a visitor sends a phone number or an address on `/forgot-password`
- **THEN** an accepted request shows one confirmation that does not depend on the account, names the 15 minutes, says to ask again when no mail arrives and to contact support without a confirmed address; a refused or failed request shows one error and keeps what was typed
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/forgot-password/ForgotPasswordForm.test.tsx` `shows the confirmation with the way out for an account without an address`, `apps/buyer/src/app/(shop)/forgot-password/ForgotPasswordForm.test.tsx` `a failed request keeps the name for another try`, `apps/buyer/src/app/(shop)/forgot-password/actions.test.ts` `reports every refusal and outage alike`

#### Scenario: Password reset: A dead link shows one message
- **WHEN** `/reset-password` has no token, or `ResetPassword` refuses it
- **THEN** one message says that the link is not valid any more and links to `/forgot-password`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/reset-password/ResetPasswordForm.test.tsx` `a missing or refused token shows one message with a link to ask again`, `apps/buyer/src/app/(shop)/reset-password/actions.test.ts` `tells a refused link from an outage`

#### Scenario: Password reset: A password of a wrong length is refused at the field
- **WHEN** a buyer enters 3 characters, or 73 bytes, on `/reset-password`
- **THEN** the field shows its own message and has the focus, nothing is sent, and a password of 72 bytes is sent
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/reset-password/ResetPasswordForm.test.tsx` `refuses a password under the minimum without a request`, `apps/buyer/src/app/(shop)/reset-password/ResetPasswordForm.test.tsx` `refuses a password over 72 bytes without a request`

#### Scenario: Password reset: The token and the password stay out of analytics
- **WHEN** a buyer with analytics consent opens the link and sets a new password
- **THEN** no `dataLayer` entry and no beacon contains the token or the password
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/reset-password/ResetPasswordForm.test.tsx` `no dataLayer entry and no beacon holds the token or the password`

#### Scenario: Password reset: The seller login links to the request screen
- **WHEN** a seller opens the seller `/login` page
- **THEN** "Quên mật khẩu?" links to `/forgot-password` on the buyer app
- **VERIFIED BY**: `apps/seller/src/features/auth/LoginForm.test.tsx` `sends a seller who forgot the password to the buyer app`
