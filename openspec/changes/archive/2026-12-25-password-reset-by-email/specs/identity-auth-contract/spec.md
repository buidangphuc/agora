## ADDED Requirements

### Requirement: The password reset contract returns nothing about the account

`RequestPasswordResetResponse` SHALL have no field, with the numbers and names of `reset_token` and `expires_at` reserved, and `AccountMailPurpose` SHALL gain `ACCOUNT_MAIL_PURPOSE_RESET_PASSWORD = 2`. `ResetPassword` SHALL keep its request and response. The comments SHALL state that both calls are public, that the answer comes before any lookup, the limits, and that the token is never logged.

#### Scenario: Password reset contract: The answer to a request has no field
- **WHEN** the descriptor test reads the identity contract
- **THEN** `RequestPasswordResetResponse` has no field and reserves the two removed ones, the other three reset messages keep their fields, and the purpose has the number 2
- **VERIFIED BY**: `contracts/platform/identity/v1/password_reset_contract_test.go` `TestPasswordReset_AnswerIsEmpty`, `contracts/platform/identity/v1/account_email_contract_test.go` `TestAccountEmail_FieldsAndCallsAreFixed`

#### Scenario: Password reset contract: Caller rules and secrets are documented
- **WHEN** a reader opens the comments of `RequestPasswordReset` and `ResetPassword`
- **THEN** they name the error codes, the size limit, the mail cap, the 15-minute life, the single use and "never logged"
- **VERIFIED BY**: `contracts/platform/identity/v1/password_reset_contract_test.go` `TestPasswordReset_CallerRulesAreDocumented`
