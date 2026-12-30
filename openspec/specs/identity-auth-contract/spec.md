# identity-auth-contract Specification

## Purpose
AuthService proto contract for session continuity: AuthResult carries a refresh token and RefreshSession renews a session.

## Requirements

### Requirement: AuthResult carries a refresh token

`AuthResult` in `platform/identity/v1/identity.proto` SHALL declare `string refresh_token = 4` and `google.protobuf.Timestamp refresh_expires_at = 5`, leaving fields 1-3 unchanged. `refresh_token` is opaque to clients and is empty when the server does not issue a refresh token (for example a grace replay whose successor the server cannot rebuild because its key changed); the client then keeps the token it holds. Grace semantics: replaying the immediately previous refresh token within 60 s (inclusive) of its rotation SHALL return a fresh access token for the same sid and the SAME successor `refresh_token` as the first call; after 60 s the replay is reuse, SHALL return `Unauthenticated` and SHALL revoke the session. A token older than the immediately previous one is reuse at any time.

#### Scenario: Fields exist with the agreed numbers
- **WHEN** the compiled `AuthResult` descriptor is inspected
- **THEN** `refresh_token` is field 4 of type string and `refresh_expires_at` is field 5 of type `google.protobuf.Timestamp`, and fields 1, 2, 3 keep their names, types and numbers
- **VERIFIED BY**: `contracts` descriptor check run by the CI of `contracts`/`buf build` plus a generated-code field-number assertion in the generated-code task (tasks 2.1)

#### Scenario: Change is backward compatible
- **WHEN** `buf breaking --against` the committed HEAD runs on the proto
- **THEN** it exits 0 with no findings
- **VERIFIED BY**: `make contract-breaking`

#### Scenario: Boundary, sessions disabled
- **WHEN** an `AuthResult` is serialised with `refresh_token` unset
- **THEN** it round-trips with an empty string and an unset `refresh_expires_at`
- **VERIFIED BY**: Go round-trip test `contracts/platform/identity/v1/authresult_roundtrip_test.go` (tasks 2.1)

### Requirement: AuthService exposes RefreshSession

`AuthService` SHALL declare `rpc RefreshSession(RefreshSessionRequest) returns (RefreshSessionResponse)`. `RefreshSessionRequest` SHALL have `string refresh_token = 1`. `RefreshSessionResponse` SHALL have `AuthResult result = 1` holding a new access token and the rotated refresh token. The RPC comment SHALL state that it is public (no Principal or scope), is not retried by callers, and returns `Unauthenticated` for an unknown, expired, revoked or reused token and for an empty or malformed one. The comment SHALL also state the grace semantics above.

#### Scenario: Service and messages exist in every generated language
- **WHEN** `buf generate` runs
- **THEN** the Go, Python, JVM and TS outputs each expose `RefreshSession`, `RefreshSessionRequest.refresh_token` and `RefreshSessionResponse.result`
- **VERIFIED BY**: `make contract-proto` followed by a grep of each generated tree (tasks 2.2)

#### Scenario: Lint passes
- **WHEN** `buf lint` runs on the proto
- **THEN** it exits 0 (request/response naming follows the existing `<Rpc>Request`/`<Rpc>Response` convention)
- **VERIFIED BY**: `make contract-lint`

#### Scenario: Error contract is documented
- **WHEN** a reader opens the `RefreshSession` RPC comment in the proto
- **THEN** it names `Unauthenticated` for unknown, expired, revoked, reused, empty and malformed tokens, states the RPC is public and not retried, says reuse revokes the session, and states the grace semantics (previous token within 60 s inclusive: fresh access token, same sid, same successor `refresh_token`; after 60 s, or any older token: reuse)
- **VERIFIED BY**: `contracts/platform/identity/v1/authresult_roundtrip_test.go` `TestRefreshSession_DocComment_Scenarios_ErrorContractAndGrace`; behaviour is verified in session-refresh

#### Scenario: Existing RPCs are untouched
- **WHEN** the proto diff is reviewed
- **THEN** `buf breaking` reports no findings, and the diff adds only the listed symbols (checked in review)
- **VERIFIED BY**: `make contract-breaking` plus diff review

#### Scenario: Empty or malformed token is documented as Unauthenticated
- **WHEN** a reader checks the contract for `RefreshSessionRequest.refresh_token` that is empty or malformed
- **THEN** the proto comment and this spec state the result is `Unauthenticated`, the same code as for an unknown token (no distinguishing oracle)
- **VERIFIED BY**: proto comment review (tasks 1.3); behaviour verified in identity-session-refresh

#### Scenario: Grace replay semantics are documented
- **WHEN** a reader checks the contract for a replay of the immediately previous refresh token
- **THEN** the proto comment states: at 60 s inclusive or less, fresh access token, same sid and the same successor `refresh_token`; after 60 s, `Unauthenticated` and session revoked; a token older than the previous one is reuse at any time
- **VERIFIED BY**: `contracts/platform/identity/v1/authresult_roundtrip_test.go` `TestRefreshSession_DocComment_Scenarios_ErrorContractAndGrace`; behaviour is verified in session-refresh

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

### Requirement: The address contract names units by code

`platform.identity.v1` SHALL have the enum `Province` with one value per province of `contracts/admin-units/units.json`, whose number is the
official code, and 0 for unspecified. `Address`, `CreateAddressRequest` and `UpdateAddressRequest` SHALL carry `province` and `ward_code`;
the fields `ward`, `district` and `city` SHALL be removed and their numbers and names reserved. `Address` SHALL also carry `province_name`
and `ward_name`, documented as read-only and derived from the codes.

#### Scenario: The enum is the list of provinces
- **WHEN** the enum is compared with the provinces of the data
- **THEN** both have the same 34 codes, and the name of each value is the name of its province without accents
- **VERIFIED BY**: `contracts/admin-units/units_test.go` `TestProvinceEnumIsTheListOfProvinces`

#### Scenario: Address messages carry codes and no free text
- **WHEN** the descriptor test reads the three address messages
- **THEN** each has `province` and `ward_code`, none has `ward`, `district` or `city`, the removed names and numbers are reserved, and the requests have no name of a unit
- **VERIFIED BY**: `contracts/platform/identity/v1/address_contract_test.go` `TestAddressMessagesCarryCodes`
