## MODIFIED Requirements

### Requirement: Identity carries the referral code and announces UserRegistered

`AuthService` SHALL gain `GetMyAccount(GetMyAccountRequest) returns (GetMyAccountResponse)` with `GetMyAccountRequest {}` (no fields) and `GetMyAccountResponse {user_id=1 (string), created_at=2 (google.protobuf.Timestamp), email=3 (string), email_verified=4 (bool), pending_email=5 (string), phone=6 (string), display_name=7 (string)}`; its comment SHALL state it is principal-scoped (the caller sees only their own account, no request field selects a user) and routed at the gateway for any signed-in user. `RegisterRequest` in `platform/identity/v1/identity.proto` SHALL gain `string referral_code = 4`, accepted on the public Register RPC (no principal; the code grants no role or access); `password=2`, `role=3` SHALL be unchanged, the number and the name of `username=1` SHALL be reserved, and `phone=8` and `display_name=9` SHALL carry the login and the optional name. The file SHALL define `message UserRegistered {user_id=1 (string), referral_code=2 (string), registered_at=3 (google.protobuf.Timestamp)}`. The comments SHALL state: `referral_code` is optional and never fails Register; `UserRegistered` is published on `identity.events`, key = user id, `EventEnvelope.type` "platform.identity.v1.UserRegistered", through the outbox in the same transaction as the user row, once per registration, with an empty `referral_code` when none was supplied; consumers are idempotent on the event id. `UserRegistered` and the referral events are internal-only and never exposed at the gateway.

#### Scenario: Q7 referral welcome contract: RegisterRequest carries an optional referral code
- **WHEN** the descriptor test reads `RegisterRequest`
- **THEN** fields 1 to 3 equal the committed expectations and `referral_code`=4 is a string
- **VERIFIED BY**: Go test `contracts/platform/referral/v1/q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: UserRegistered message is fixed
- **WHEN** the descriptor test reads `UserRegistered`
- **THEN** it has exactly `user_id`=1 string, `referral_code`=2 string, `registered_at`=3 `google.protobuf.Timestamp`
- **VERIFIED BY**: Go test `contracts/platform/referral/v1/q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: UserRegistered without a code round-trips
- **WHEN** a `UserRegistered` with an empty `referral_code` and a 26-character `user_id` is serialised and parsed
- **THEN** every field parses back equal and `referral_code` is the empty string (the field is absent on the wire)
- **VERIFIED BY**: Go test `contracts/platform/referral/v1/q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: Old readers skip the referral code
- **WHEN** bytes of a `RegisterRequest` carrying field 4 are parsed with a schema that knows only fields 1-3
- **THEN** parsing succeeds, fields 1-3 are intact and field 4 is skipped without error
- **VERIFIED BY**: Go test `contracts/platform/referral/v1/q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: UserRegistered semantics are documented
- **WHEN** a reader opens the comments of `RegisterRequest.referral_code` and `UserRegistered`
- **THEN** they contain "never fails", `identity.events`, "platform.identity.v1.UserRegistered", "same transaction" and "idempotent"
- **VERIFIED BY**: Go test `contracts/platform/referral/v1/q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: Missing never-fails note is caught
- **WHEN** the comment helper runs against a fixture `referral_code` comment lacking "never fails"
- **THEN** the helper reports failure (the test expects it), proving a missing note is caught
- **VERIFIED BY**: Go test `contracts/platform/referral/v1/q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: GetMyAccount exists on AuthService
- **WHEN** the descriptor test reads `AuthService`
- **THEN** it lists every earlier RPC unchanged, the three account email calls, and `GetMyAccount` with request `GetMyAccountRequest` (zero fields) and response `GetMyAccountResponse` (`user_id`=1 string, `created_at`=2 `google.protobuf.Timestamp`, `email`=3 string, `email_verified`=4 bool, `pending_email`=5 string)
- **VERIFIED BY**: Go test `contracts/platform/referral/v1/q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: GetMyAccount scope is documented
- **WHEN** a reader opens the `GetMyAccount` comment to learn whose account it returns and who may call it
- **THEN** it contains "principal-scoped", "own account", "no request field" and "any signed-in user"
- **VERIFIED BY**: comment-text assertion in `q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: GetMyAccount response round-trips
- **WHEN** a `GetMyAccountResponse` with a `user_id` and `created_at` 2026-11-06T00:00:00Z is serialised and parsed, and one with unset `created_at` is serialised and parsed
- **THEN** the first parses back equal and the second parses back with `created_at` unset
- **VERIFIED BY**: Go test `q7_contract_compat_test.go` (tasks 2.1)

#### Scenario: Q7 referral welcome contract: Missing principal-scope note is caught
- **WHEN** the comment helper runs against a fixture `GetMyAccount` comment lacking "principal-scoped"
- **THEN** the helper reports failure (the test expects it)
- **VERIFIED BY**: comment-text assertion in `q7_contract_compat_test.go` (tasks 2.1)
