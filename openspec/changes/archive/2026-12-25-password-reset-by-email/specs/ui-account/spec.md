## ADDED Requirements

### Requirement: Buyers replace a forgotten password through a mailed link

The login pages of the buyer and the seller app SHALL link to `/forgot-password` of the buyer app, which asks for the username and shows the same confirmation for every username. A call that is refused or fails SHALL show one error that does not depend on the account. The mailed link SHALL open `/reset-password`, which SHALL read the token from the URL fragment, remove the fragment before anything else runs, and post it with the new password. A password under 4 characters or over 72 bytes SHALL show a message at the field and send nothing. A successful reset SHALL lead to the login page without signing in.

#### Scenario: Password reset: A buyer sets a new password from the mailed link
- **WHEN** a buyer with a confirmed address, two sessions and an unused hand-off code asks for a link in the browser, opens it and sets a new password
- **THEN** the address bar holds no token, the login page is open without a session, both sessions are refused at refresh and at the gateway, the hand-off code and the old password are refused, the new password signs in, and the link is refused the second time
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/password_reset_ui.feature` `Password reset: A buyer sets a new password from the mailed link`, `apps/buyer/src/app/(shop)/reset-password/ResetPasswordForm.test.tsx` `removes the token from the address and goes to the login page after the reset`, `apps/buyer/src/features/auth/forms.test.tsx` `links to the page that asks for a reset link`

#### Scenario: Password reset: The request screen shows one confirmation
- **WHEN** a visitor sends a username on `/forgot-password`
- **THEN** an accepted request shows one confirmation that does not depend on the account, names the 15 minutes, says to ask again when no mail arrives and to contact support without a confirmed address; a refused or failed request shows one error and keeps the username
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
