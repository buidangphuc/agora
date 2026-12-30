## MODIFIED Requirements

### Requirement: CreateLabeler contract

`platform.identity.v1.AccountAdminService` SHALL define `CreateLabeler(CreateLabelerRequest) returns (CreateLabelerResponse)`
where the request has exactly `identifier` and the response exactly `user_id` and `one_time_password`. The RPC comment SHALL state:
admin only, one-time password shown once and never stored in clear text or logged, new password required at first login,
no consent rows, `UserRegistered` not emitted, audit-first with audit action `labeler.create` (target_type `user`), and
the errors INVALID_ARGUMENT (neither a phone number nor an email address), ALREADY_EXISTS and UNAVAILABLE (audit store down,
nothing created). The one-time password SHALL be documented as 22 base64url characters (at least 128 bits).

#### Scenario: CreateLabeler shape

- **WHEN** the descriptors of `CreateLabelerRequest` and `CreateLabelerResponse` are read
- **THEN** the request has exactly `identifier` and the response exactly `user_id` and `one_time_password`, and no password field exists on the request
- **VERIFIED BY**: `contracts/platform/identity/v1/identity_contract_test.go` `TestCreateLabelerShape`

#### Scenario: CreateLabeler documentation

- **WHEN** the leading comment of `CreateLabeler` is read
- **THEN** it mentions admin only, one-time password of 22 base64url characters, first login, audit-first with UNAVAILABLE when the audit store is down, ALREADY_EXISTS for a taken phone number or email address, INVALID_ARGUMENT with the identifier rule, and `labeler.create`
- **VERIFIED BY**: `contracts/platform/identity/v1/identity_contract_test.go` `TestCreateLabelerDocumented`

#### Scenario: Audit catalogue gains labeler.create

- **WHEN** the action catalogue in `platform/audit/v1/audit.proto` is read
- **THEN** it lists `labeler.create` under the heading `Action catalogue (27)` (was `(26)`), and the existing test `TestWriteAuditEventRequest_Catalogue_Scenario_TrustContractCatalogueTestRejectsAMissingAction` in `contracts/platform/audit/v1/auditquery_roundtrip_test.go` (fixture `catalogue`, `checkCatalogue`, count 26 and heading `Action catalogue (26)`) is updated to 27 with `labeler.create` added to the fixture
- **VERIFIED BY**: `contracts/platform/identity/v1/identity_contract_test.go` `TestAuditCatalogueHasLabelerCreate`

#### Scenario: CreateLabelerRequest has no password field

- **WHEN** the descriptor of `CreateLabelerRequest` is read
- **THEN** it does not contain a password, so an admin cannot choose or reject a password and the secret is never sent by the caller
- **VERIFIED BY**: `contracts/platform/identity/v1/identity_contract_test.go` `TestCreateLabelerRequestHasNoPassword`

#### Scenario: AuthResult carries must_change_password

- **WHEN** the descriptor of `AuthResult` is read
- **THEN** it has a `bool must_change_password` field with a new field number and no existing field is renumbered; its comment states that while true the issued token carries an empty scope list, `ChangePassword` accepts it only for the caller's own user_id, `Refresh` re-reads the flag so a refreshed token stays restricted, and the new password must follow the existing password policy and differ from the one-time password
- **VERIFIED BY**: `contracts/platform/identity/v1/identity_contract_test.go` `TestAuthResultMustChangePassword`

#### Scenario: CreateLabeler documents admin-only scope

- **WHEN** the leading comment of `CreateLabeler` is read
- **THEN** it states the caller needs permission `staff.manage`, so a non-admin principal is denied with PERMISSION_DENIED
- **VERIFIED BY**: `contracts/platform/identity/v1/identity_contract_test.go` `TestCreateLabelerScopeDocumented`
