## ADDED Requirements

### Requirement: An erased account keeps no email address

The erasure transaction SHALL clear `email`, `pending_email` and `email_verified_at` and delete the `account_mails` rows of the user.

#### Scenario: Account email: The address of an erased account is gone from both databases
- **WHEN** an account with a confirmed address and a pending address is erased
- **THEN** neither address is found in `identity_db` or `notification_db`, and no `account_mails` or `mock_mails` row of the user remains

#### Scenario: Account email: Erasure removes the address of that user only
- **WHEN** one of two users with a confirmed address, a pending address and an open mail is erased
- **THEN** the three columns of the erased user are null, no mail row of that user exists, and the other user is not changed
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestEraseOneRemovesTheEmailAddress`
