## ADDED Requirements

### Requirement: The account email contract keeps addresses and tokens out of events

`platform/identity/v1/identity.proto` SHALL gain `RegisterRequest.email = 7`, `GetMyAccountResponse {email = 3, email_verified = 4, pending_email = 5}`, the calls `SetMyEmail`, `ResendEmailVerification` and `ConfirmEmail` on `AuthService`, the service `AccountMailService` with `IssueAccountMail`, the enum `AccountMailPurpose` and the event `AccountMailRequested {mail_id = 1, purpose = 2}`. The event SHALL have no other field. The comments SHALL state who may call each method, that the token is a secret that is never logged, and that `IssueAccountMail` is internal and not exposed at the gateway.

#### Scenario: Account email contract: Fields and calls have fixed names and numbers
- **WHEN** the descriptor test reads the identity contract
- **THEN** every field, call and enum value above has the listed name, type and number, and `buf breaking` reports nothing
- **VERIFIED BY**: `contracts/platform/identity/v1/account_email_contract_test.go` `TestAccountEmail_FieldsAndCallsAreFixed`, `contracts/platform/identity/v1/identity_contract_test.go` `TestIdentityAdditionsAreAdditive`

#### Scenario: Account email contract: The mail event has no address and no token
- **WHEN** the descriptor test reads `AccountMailRequested`
- **THEN** its fields are exactly `mail_id` and `purpose`, and a field named like an address, a token or a link is not present
- **VERIFIED BY**: `contracts/platform/identity/v1/account_email_contract_test.go` `TestAccountEmail_EventHasNoAddressOrToken`

#### Scenario: Account email contract: Caller rules and secrets are documented
- **WHEN** a reader opens the comments of the four calls
- **THEN** they name the principal, the error codes, the 24-hour life, the mail cap, "never logged", and "not exposed at the gateway" for `IssueAccountMail`
- **VERIFIED BY**: `contracts/platform/identity/v1/account_email_contract_test.go` `TestAccountEmail_CallerRulesAreDocumented`
