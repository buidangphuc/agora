## ADDED Requirements

### Requirement: An account can hold one confirmed email address

`Register` SHALL accept an optional `email`, and `SetMyEmail` SHALL set or change the address of the calling user after a check of the current password. The service SHALL trim the address, lower-case its domain, and refuse with `INVALID_ARGUMENT` an address longer than 254 characters, with white space, control characters or non-ASCII characters, or without one local part and a domain with a dot. In one transaction it SHALL lock the user row, store the address as `pending_email`, disable the open `VERIFY_EMAIL` mails of the user, and insert one `account_mails` row and one `AccountMailRequested` outbox row. The event SHALL carry a mail id and a purpose, and neither an address nor a token. The confirmed address SHALL stay in force until the new one is confirmed. The address SHALL NOT be unique across accounts, and no call SHALL look an account up by address. A wrong password SHALL return `PERMISSION_DENIED`.

#### Scenario: Account email: A registered address is confirmed through the mailed link
- **WHEN** a visitor registers through the gateway with an address, the mail reaches the mock mailbox and the token of its link is sent to `ConfirmEmail` without a session
- **THEN** `GetMyAccount` shows the address as confirmed and no pending address, a second use of the token is refused, and the logs of `identity` and `notification` hold neither the address nor the token

#### Scenario: Account email: Registration with an address writes one mail and one event without the address
- **WHEN** `Register` is called with an address, once with and once without configured legal versions
- **THEN** the user has the address as `pending_email` and no confirmed address, exactly one `account_mails` row without a token hash exists, and exactly one `AccountMailRequested` row whose payload contains neither the address nor a token
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_email_test.go` `TestRegisterWithEmailWritesOneMailAndOneEventWithoutTheAddress`

#### Scenario: Account email: Registration without an address requests no mail
- **WHEN** `Register` is called without an address
- **THEN** the account exists, and no `account_mails` row and no `AccountMailRequested` row is written
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_email_test.go` `TestRegisterWithoutEmailRequestsNoMail`

#### Scenario: Account email: An invalid address is refused
- **WHEN** `Register` or `SetMyEmail` receives an address of 255 characters, with a line break, with a second at sign, without a domain dot or with a display name
- **THEN** the call fails `INVALID_ARGUMENT` naming `email`, and no account, mail or event is written
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_email_test.go` `TestNormalizeEmail`, `contexts/identity/identity/internal/identity/account_email_test.go` `TestInvalidEmailWritesNothing`

#### Scenario: Account email: A stolen session without the password cannot change the address
- **WHEN** `SetMyEmail` is called with a valid session and a wrong or an empty password
- **THEN** the call fails `PERMISSION_DENIED` or `INVALID_ARGUMENT`, the addresses are unchanged, and no mail and no event is written
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_email_test.go` `TestSetMyEmailWithoutThePasswordWritesNothing`, `contexts/identity/identity/internal/rpc/account_email_test.go` `TestAccountEmailErrorCodes`

#### Scenario: Account email: A password that changed during the call refuses the address
- **WHEN** the password hash of the user differs from the one that `SetMyEmail` compared at the moment the user row is locked
- **THEN** the call fails like a wrong password and nothing is written
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestSetPendingEmailRefusesAStalePasswordHash`

#### Scenario: Account email: A failing enqueue rolls everything back
- **WHEN** the `AccountMailRequested` row cannot be enqueued during registration or `SetMyEmail`
- **THEN** the call fails, no account is created, and the pending address and the earlier mails are unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestAccountMailEnqueueFailureRollsBack`

#### Scenario: Account email: The confirmed address stays until the new one is confirmed
- **WHEN** a user with a confirmed address sets another one
- **THEN** `GetMyAccount` returns the old address as confirmed and the new one as pending, and after the confirmation only the new one
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/account_email_test.go` `TestGetMyAccountShowsConfirmedAndPendingEmail`

#### Scenario: Account email: A caller without a user principal cannot set or resend an address
- **WHEN** `SetMyEmail` and `ResendEmailVerification` are called on `identity` with no principal, and with a service principal
- **THEN** the first is `UNAUTHENTICATED` and the second `PERMISSION_DENIED`, and nothing is written
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/account_email_test.go` `TestAccountEmailCallsNeedAUser`

### Requirement: Verification mails are capped per user

`SetMyEmail` and `ResendEmailVerification` SHALL refuse with `RESOURCE_EXHAUSTED` when the newest `VERIFY_EMAIL` mail of the user is younger than 60 seconds, or when 3 such mails were created in the last hour, the one of the registration included. A refused call SHALL write nothing. The count SHALL be taken under the user row lock. `ResendEmailVerification` without a pending address SHALL return `FAILED_PRECONDITION`. A new mail SHALL disable the earlier links of the user.

#### Scenario: Account email: The fourth mail in an hour is refused
- **WHEN** a user asked for 3 mails within an hour, each more than 60 seconds apart, and asks for a fourth
- **THEN** the call fails `RESOURCE_EXHAUSTED` and writes no mail and no event, and a request one hour after the first mail succeeds
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_email_test.go` `TestMailCapPerHour`

#### Scenario: Account email: A second mail within 60 seconds is refused
- **WHEN** a user asks for a mail 59 seconds and then 60 seconds after the last one, with 8 concurrent requests at the second moment
- **THEN** the first request fails `RESOURCE_EXHAUSTED` and exactly one of the concurrent ones succeeds
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_email_test.go` `TestMailCapPerMinute`

#### Scenario: Account email: Resending without a pending address is refused
- **WHEN** a user without a pending address calls `ResendEmailVerification`
- **THEN** the call fails `FAILED_PRECONDITION` and writes no mail and no event
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_email_test.go` `TestResendNeedsAPendingAddress`

### Requirement: A mailed link confirms exactly the address it was sent to

`ConfirmEmail` SHALL be public: the token is the credential. In one transaction it SHALL lock the user row, claim the token with a conditional update (not used, not expired, 24 hours of life), move `pending_email` to `email`, set `email_verified_at`, clear `pending_email`, disable the other open mails of the user and mark the unused password-reset tokens used. An unknown, used, expired or replaced link SHALL get one `INVALID_ARGUMENT` error that does not tell the cases apart, and SHALL change nothing. The response SHALL NOT contain the address.

#### Scenario: Account email: Concurrent confirmations have one winner
- **WHEN** 8 calls to `ConfirmEmail` with one valid token run at the same time
- **THEN** exactly one succeeds, the other 7 fail, and the address is confirmed once
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestConfirmEmailConcurrentCallsHaveOneWinner`

#### Scenario: Account email: An unknown, used or expired link is refused with one error
- **WHEN** `ConfirmEmail` receives an empty token, an unknown token, a used token, and a token at its expiry
- **THEN** each call fails `INVALID_ARGUMENT` with the same message and the account is unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestConfirmEmailRefusesUnknownUsedAndExpiredLinks`, `contexts/identity/identity/internal/rpc/account_email_test.go` `TestConfirmEmailIsPublicWithOneError`

#### Scenario: Account email: A link for a replaced address is refused
- **WHEN** a user gets a link for one address, sets another address and then opens the first link
- **THEN** the call fails and neither address is confirmed
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestConfirmEmailRefusesALinkOfAReplacedAddress`

#### Scenario: Account email: A confirmation ends unused password-reset tokens
- **WHEN** a user with an unused password-reset token confirms an address
- **THEN** that token no longer resets the password
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestConfirmEmailEndsUnusedResetTokens`

### Requirement: A new password cancels an unconfirmed address

`ChangePassword` and `ResetPassword` SHALL, in the transaction that stores the new password, clear `pending_email` and disable the open `VERIFY_EMAIL` mails of the user. The confirmed address SHALL stay.

#### Scenario: Account email: An address set with the old password cannot be confirmed after a password change or reset
- **WHEN** somebody who knows the old password sets an address, the owner changes or resets the password, and the earlier link is opened
- **THEN** the confirmation fails, no address is pending, and the confirmed address is unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_email_test.go` `TestNewPasswordCancelsAnUnconfirmedAddress`

### Requirement: Only the notification service can turn a mail id into a link token

`AccountMailService.IssueAccountMail` SHALL require the service principal `service-notification` with scope `identity.mail`, which no user role holds. It SHALL lock the user row, mint 32 bytes from the system random source, store only the SHA-256 hash in the `account_mails` row in place of an earlier one, and return the purpose, the user id, the address that is pending at that moment, the raw token and the expiry. For an unknown, used, expired or disabled mail, an erased user or a user without a pending address it SHALL return `FAILED_PRECONDITION` and mint nothing. It SHALL NOT log the address or the token.

#### Scenario: Account email: The notification service gets the pending address and a token
- **WHEN** `service-notification` with scope `identity.mail` calls `IssueAccountMail` for an open mail
- **THEN** the answer has the pending address, the user id, the purpose, the expiry of the mail and a token of 43 base64url characters whose SHA-256 hash is the only trace of it in the database
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/account_email_test.go` `TestIssueAccountMailReturnsAddressAndToken`

#### Scenario: Account email: A second issue replaces the first token
- **WHEN** `IssueAccountMail` is called twice for one mail id
- **THEN** the first token can no longer confirm the address and the second one can
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestIssueAccountMailAgainReplacesTheToken`

#### Scenario: Account email: A mail that is no longer valid is not deliverable
- **WHEN** `IssueAccountMail` is called for an unknown, a used, an expired and a disabled mail, for a mail of an erased user and for a user without a pending address
- **THEN** each call fails `FAILED_PRECONDITION` and no token hash is stored
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestIssueAccountMailNotDeliverable`

#### Scenario: Account email: Other callers cannot get a link token
- **WHEN** `IssueAccountMail` is called without a principal, by a user, by `service-notification` without the scope and by another service with the scope
- **THEN** the first call is `UNAUTHENTICATED`, the others are `PERMISSION_DENIED`, and no token is minted
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/account_email_test.go` `TestIssueAccountMailRefusesOtherCallers`, `contexts/identity/identity/internal/authz/account_email_test.go` `TestIdentityMailScopeBelongsToNotificationOnly`

### Requirement: The gateway routes the email calls and not the call-back

The gateway SHALL forward `SetMyEmail` and `ResendEmailVerification` for signed-in callers with their session id, SHALL refuse them with 401 for anonymous callers, and SHALL forward `ConfirmEmail` for everybody. It SHALL NOT route `AccountMailService`.

#### Scenario: Account email: The gateway forwards the signed-in email calls with the session
- **WHEN** a signed-in user calls `SetMyEmail` and `ResendEmailVerification` through the gateway
- **THEN** `identity` receives each call once with the principal and the session id of the caller
- **VERIFIED BY**: `edge/gateway/internal/edge/auth_account_email_test.go` `TestAccountEmailCallsAreForwardedWithTheSession`

#### Scenario: Account email: An anonymous caller is refused at the edge
- **WHEN** a caller without a token calls `SetMyEmail` and `ResendEmailVerification` through the gateway
- **THEN** both answer 401 and `identity` receives no call
- **VERIFIED BY**: `edge/gateway/internal/edge/auth_account_email_test.go` `TestAccountEmailCallsNeedASession`

#### Scenario: Account email: A link is confirmed at the edge without a session
- **WHEN** a caller without a token calls `ConfirmEmail` through the gateway
- **THEN** `identity` receives the call once, and a refusal by `identity` is not retried
- **VERIFIED BY**: `edge/gateway/internal/edge/auth_account_email_test.go` `TestConfirmEmailIsPublicAtTheEdge`

#### Scenario: Account email: The call-back is not reachable from outside
- **WHEN** an anonymous and a signed-in caller post `AccountMailService/IssueAccountMail` to the gateway with the principal headers of `service-notification`
- **THEN** the gateway answers 404 and `identity` receives no call
- **VERIFIED BY**: `edge/gateway/internal/edge/auth_account_email_test.go` `TestAccountMailIsNotRoutedForSpoofedServicePrincipals`
