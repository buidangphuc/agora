## ADDED Requirements

### Requirement: Buyers give, change and confirm an email address

The sign-up form SHALL require an email address and show an address error at the field. `/account/security` SHALL show an email block with the confirmed address, the pending address, a form that changes the address with the current password, and a control that sends the link again. `/verify-email` SHALL read the token from the URL fragment, remove the fragment with `history.replaceState` before anything else runs, and call `ConfirmEmail` only when the user presses the button. An unknown, used or expired link SHALL show one message with a link to `/account/security`. The page SHALL be `noindex` and SHALL work without a session.

#### Scenario: Account email: A new buyer confirms the address from the mailed link
- **WHEN** a visitor signs up in the browser with an address, opens the mailed link and presses the confirm button
- **THEN** the page reports success, the address bar holds no token, and `/account/security` shows the address as confirmed

#### Scenario: Account email: The sign-up form refuses a missing address
- **WHEN** a visitor submits the sign-up form without an address or with an invalid one
- **THEN** the form shows an error at the field and makes no `Register` call
- **VERIFIED BY**: `apps/buyer/src/features/auth/RegisterForm.test.tsx` `requires a valid email address`

#### Scenario: Account email: The security page shows the state of the address
- **WHEN** a user without an address, with a pending address, and with a confirmed and a pending address opens `/account/security`
- **THEN** the block shows the matching state, and the resend control only while an address is pending
- **VERIFIED BY**: `apps/buyer/src/features/account/EmailBlock.test.tsx` `shows no, a pending and a confirmed address`

#### Scenario: Account email: A refused change is reported and keeps the address
- **WHEN** the change is refused for a wrong password, an invalid address or too many mails
- **THEN** the block shows a message for that reason and still shows the earlier address
- **VERIFIED BY**: `apps/buyer/src/features/account/EmailBlock.test.tsx` `a refused change %s`

#### Scenario: Account email: Opening the link confirms nothing without the button
- **WHEN** the page is opened with a token in the fragment and the button is not pressed
- **THEN** no `ConfirmEmail` call is made and the fragment is gone from the address
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/verify-email/VerifyEmail.test.tsx` `removes the token from the address and waits for the button`

#### Scenario: Account email: An invalid link shows one message
- **WHEN** the page has no token, or `ConfirmEmail` refuses it
- **THEN** one message says that the link is not valid any more and links to `/account/security`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/verify-email/VerifyEmail.test.tsx` `a missing or refused token shows one message`
