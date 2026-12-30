## MODIFIED Requirements

### Requirement: A refusal names its cause by a reason code

A refusal that an app has to tell apart from another one SHALL carry a `google.rpc.ErrorInfo` whose domain is the service and
whose reason is listed in `contracts/testdata/refusal-reasons.json`. `identity` SHALL send `CURRENT_PASSWORD_WRONG` with
`PERMISSION_DENIED` for a wrong current password of `ChangePassword` and `SetMyEmail`, `TERMS_OUTDATED`,
`PRIVACY_POLICY_OUTDATED` and `EMAIL_INVALID` with `INVALID_ARGUMENT` for `Register`, and one of `OPEN_ORDERS`, `OPEN_RETURNS`,
`WALLET_BALANCE`, `WALLET_DEBT` and `PENDING_PAYOUTS` for every blocker of an account deletion. The gateway SHALL forward the domain and the
reason of every `ErrorInfo` and SHALL drop its metadata. The apps SHALL compare the reason and never the text.

#### Scenario: Typed values: A wrong current password is not a lost session
- **WHEN** a labeler calls `ChangePassword` with a wrong current password
- **THEN** the call fails `PERMISSION_DENIED` with the reason `CURRENT_PASSWORD_WRONG`, and the password stays valid
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/refusal_reasons_test.go` `TestChangePasswordNamesAWrongCurrentPassword`, `contexts/identity/identity/internal/rpc/forced_password_change_test.go` `TestForcedChange_WrongOldPasswordKeepsFlag`

#### Scenario: Typed values: Register names the refused field
- **WHEN** a visitor registers with an outdated terms version, an outdated privacy version or an invalid email
- **THEN** the call fails `INVALID_ARGUMENT` with `TERMS_OUTDATED`, `PRIVACY_POLICY_OUTDATED` or `EMAIL_INVALID`, and the sign-up form shows the reload message or marks the email field
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/refusal_reasons_test.go` `TestRegisterNamesTheRefusedField`, `contexts/identity/identity/internal/rpc/refusal_reasons_test.go` `TestRegisterNamesARefusedEmail`, `apps/buyer/src/features/privacy/identityRefusals.contract.test.ts` `$reason has its own text`

#### Scenario: Typed values: Every blocker of a deletion is named
- **WHEN** a user with an open order, an open return, a balance and a pending payout asks for the deletion
- **THEN** the call fails `FAILED_PRECONDITION` with the four reasons and nothing is scheduled
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/refusal_reasons_test.go` `TestRequestAccountDeletionNamesEveryBlocker`

#### Scenario: Typed values: The gateway forwards every reason
- **WHEN** an upstream refuses with two `ErrorInfo` details, one of them with metadata
- **THEN** the client receives both domains and reasons and no metadata
- **VERIFIED BY**: `edge/gateway/internal/edge/error_info_forward_test.go` `TestEveryReasonOfAnUpstreamReachesTheClient`

#### Scenario: Typed values: The reasons of identity are in the shared table
- **WHEN** `identity` sends a reason that `refusal-reasons.json` does not list, or the table lists one that no service sends
- **THEN** the contract test fails
- **VERIFIED BY**: `contracts/refusal_reasons_contract_test.go` `TestEveryEmittedRefusalReasonIsInTheTableTheAppsRead`
