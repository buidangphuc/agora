## ADDED Requirements

### Requirement: Identity consumers generate from the source

Every unit whose `buf.gen.yaml` lists `platform/identity/v1` SHALL generate code from the platform-core source that builds. Enforcement and authz tests are owned by identity-sso-handoff and identity-seller-onboarding.

#### Scenario: Generated code compiles in Go and TypeScript consumers
- **WHEN** `go build ./...` runs in every Go consumer and `npm run typecheck` in every frontend consumer whose `buf.gen.yaml` lists `platform/identity/v1`, after regeneration
- **THEN** every command exits 0 and the generated `AuthService` client exposes `CreateHandoffCode`, `RedeemHandoffCode`, `PeekHandoffCode` and `BecomeSeller`
- **VERIFIED BY**: `platform-core/packages/proto/consumer_codegen_test.sh` check `identity-builds`

#### Scenario: An identity consumer without the generated RPCs is rejected
- **WHEN** the generated code of a consumer that lists `platform/identity/v1` lacks `BecomeSeller`
- **THEN** the codegen check fails and names the unit and `BecomeSeller`
- **VERIFIED BY**: `platform-core/packages/proto/consumer_codegen_test.sh` check `identity-builds: missing symbol rejected`

## MODIFIED Requirements

### Requirement: Lint and compatibility gates pass

`buf lint` and `buf breaking --against main` (FILE rules) SHALL exit 0 for the whole proto module after this change, and regeneration SHALL be reproducible. Enforcement and authz tests are owned by the feature slices.

#### Scenario: Lint and breaking pass
- **WHEN** `make check` runs in platform-core
- **THEN** `buf lint` and `buf breaking` both exit 0 with 0 findings
- **VERIFIED BY**: `platform-core/packages/proto/wire_gates_test.sh` checks `buf lint` and `buf breaking vs $BASE_REF`

#### Scenario: Regeneration is reproducible
- **WHEN** codegen runs twice in every Go consumer
- **THEN** both runs write the same files with the same content
- **VERIFIED BY**: `platform-core/packages/proto/consumer_codegen_test.sh` check `regen-reproducible`

## REMOVED Requirements

### Requirement: Identity consumers are regenerated

**Reason**: consumers no longer hold copies of the contract, so there is nothing to compare. The other scenarios stay, under the requirement "Identity consumers generate from the source".

**Migration**: `proto-single-source` "The contract has one source" replaces it. `scripts/repo_doctor.py` rejects a second `.proto` file.
