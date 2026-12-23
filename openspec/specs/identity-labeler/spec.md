# identity-labeler Specification

## Purpose
TBD - created by archiving change eval-contract. Update Purpose after archive.

## Requirements

### Requirement: CreateLabeler contract

`platform.identity.v1.AccountAdminService` SHALL define `CreateLabeler(CreateLabelerRequest) returns (CreateLabelerResponse)`
where the request has exactly `username` and the response exactly `user_id` and `one_time_password`. The RPC comment SHALL state:
admin only, one-time password shown once and never stored in clear text or logged, new password required at first login,
no consent rows, `UserRegistered` not emitted, audit-first with audit action `labeler.create` (target_type `user`), and
the errors INVALID_ARGUMENT (username 3..64 characters of `[a-z0-9._-]`), ALREADY_EXISTS and UNAVAILABLE (audit store down,
nothing created). The one-time password SHALL be documented as 22 base64url characters (at least 128 bits).

#### Scenario: CreateLabeler shape

- **WHEN** the descriptors of `CreateLabelerRequest` and `CreateLabelerResponse` are read
- **THEN** the request has exactly `username` and the response exactly `user_id` and `one_time_password`, and no password field exists on the request
- **VERIFIED BY**: `platform-core/packages/proto/platform/identity/v1/identity_contract_test.go` `TestCreateLabelerShape`

#### Scenario: CreateLabeler documentation

- **WHEN** the leading comment of `CreateLabeler` is read
- **THEN** it mentions admin only, one-time password of 22 base64url characters, first login, audit-first with UNAVAILABLE when the audit store is down, ALREADY_EXISTS for a taken username, INVALID_ARGUMENT with the username rule 3..64 of `[a-z0-9._-]`, and `labeler.create`
- **VERIFIED BY**: `platform-core/packages/proto/platform/identity/v1/identity_contract_test.go` `TestCreateLabelerDocumented`

#### Scenario: Audit catalogue gains labeler.create

- **WHEN** the action catalogue in `platform/audit/v1/audit.proto` is read
- **THEN** it lists `labeler.create` under the heading `Action catalogue (27)` (was `(26)`), and the existing test `TestWriteAuditEventRequest_Catalogue_Scenario_TrustContractCatalogueTestRejectsAMissingAction` in `platform-core/packages/proto/platform/audit/v1/auditquery_roundtrip_test.go` (fixture `catalogue`, `checkCatalogue`, count 26 and heading `Action catalogue (26)`) is updated to 27 with `labeler.create` added to the fixture
- **VERIFIED BY**: `platform-core/packages/proto/platform/identity/v1/identity_contract_test.go` `TestAuditCatalogueHasLabelerCreate`

#### Scenario: CreateLabelerRequest has no password field

- **WHEN** the descriptor of `CreateLabelerRequest` is read
- **THEN** it does not contain a password, so an admin cannot choose or reject a password and the secret is never sent by the caller
- **VERIFIED BY**: `platform-core/packages/proto/platform/identity/v1/identity_contract_test.go` `TestCreateLabelerRequestHasNoPassword`

#### Scenario: AuthResult carries must_change_password

- **WHEN** the descriptor of `AuthResult` is read
- **THEN** it has a `bool must_change_password` field with a new field number and no existing field is renumbered; its comment states that while true the issued token carries an empty scope list, `ChangePassword` accepts it only for the caller's own user_id, `Refresh` re-reads the flag so a refreshed token stays restricted, and the new password must follow the existing password policy and differ from the one-time password
- **VERIFIED BY**: `platform-core/packages/proto/platform/identity/v1/identity_contract_test.go` `TestAuthResultMustChangePassword`

#### Scenario: CreateLabeler documents admin-only scope

- **WHEN** the leading comment of `CreateLabeler` is read
- **THEN** it states the caller needs scope `admin`, so a non-admin principal is denied with PERMISSION_DENIED
- **VERIFIED BY**: `platform-core/packages/proto/platform/identity/v1/identity_contract_test.go` `TestCreateLabelerScopeDocumented`

### Requirement: Consent lookup contract

`platform.identity.v1.ConsentLookupService` SHALL define `GetUserConsent(GetUserConsentRequest { user_id, purpose }) returns
(GetUserConsentResponse { granted })`, with `purpose` of the existing enum type `ConsentPurpose` (not a string). The RPC comment
SHALL state scope `consent.read`, held by service principal `service-team-eval` only and granted to no role, that
`CONSENT_PURPOSE_UNSPECIFIED` returns INVALID_ARGUMENT, and that the latest record wins with ties broken by the highest record id.

#### Scenario: GetUserConsent shape

- **WHEN** the descriptors of the service and its messages are read
- **THEN** the service has exactly one RPC `GetUserConsent`, the request exactly `user_id` (string) and `purpose` (`ConsentPurpose`), the response exactly `granted` (bool)
- **VERIFIED BY**: `platform-core/packages/proto/platform/identity/v1/identity_contract_test.go` `TestConsentLookupShape`

#### Scenario: Unspecified purpose is documented as invalid

- **WHEN** the leading comment of `GetUserConsent` is read
- **THEN** it states `CONSENT_PURPOSE_UNSPECIFIED` returns INVALID_ARGUMENT and that the latest record wins, ties broken by the highest record id
- **VERIFIED BY**: `platform-core/packages/proto/platform/identity/v1/identity_contract_test.go` `TestConsentLookupUnspecifiedDocumented`

#### Scenario: Consent scope documented

- **WHEN** the leading comment of `GetUserConsent` is read
- **THEN** it names scope `consent.read` and principal `service-team-eval` and does not name `identity.read`
- **VERIFIED BY**: `platform-core/packages/proto/platform/identity/v1/identity_contract_test.go` `TestConsentLookupScopeDocumented`

### Requirement: Identity additions are backward compatible

The identity and audit additions SHALL be purely additive.

#### Scenario: Identity and audit protos pass the gates

- **WHEN** `buf lint` and `buf breaking --against main` run on `platform-core/packages/proto`
- **THEN** both exit 0 for `identity.proto` and `audit.proto`, and `UserErased` is untouched (team-eval consumes the existing event, no proto change)
- **VERIFIED BY**: `platform-core/packages/proto/platform/identity/v1/identity_contract_test.go` `TestIdentityAdditionsAreAdditive`

#### Scenario: A breaking identity edit is rejected

- **WHEN** the test copies the proto tree to a temporary directory, renumbers or removes an existing identity or audit field in the copy and runs `buf breaking <copy> --against <unmodified tree>`
- **THEN** `buf breaking` fails with a non-zero exit and the working tree is left untouched
- **VERIFIED BY**: `platform-core/packages/proto/platform/identity/v1/identity_contract_test.go` `TestIdentityBreakingEditRejected`
