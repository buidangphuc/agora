## MODIFIED Requirements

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
