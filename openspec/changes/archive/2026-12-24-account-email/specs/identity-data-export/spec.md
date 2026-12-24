## ADDED Requirements

### Requirement: The export contains the email address of the caller

The `account` object of `ExportMyData` SHALL contain `email`, `email_verified_at` and `pending_email`, each `null` when it is not set. The document SHALL NOT contain a mail id, a link token or its hash.

#### Scenario: Account email: The export shows the confirmed and the pending address
- **WHEN** a user with a confirmed address, a pending address and an open mail exports the data
- **THEN** `account` has both addresses and the time of the confirmation, and the document does not contain the token hash or the mail id
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/account_email_test.go` `TestExportShowsConfirmedAndPendingEmail`

#### Scenario: Account email: The export of an account without an address has null values
- **WHEN** a user without an address exports the data
- **THEN** `email`, `email_verified_at` and `pending_email` are `null`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/account_email_test.go` `TestExportWithoutEmailHasNulls`
