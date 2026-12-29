## MODIFIED Requirements

### Requirement: The change is backward compatible and generated

Every edit SHALL be additive so that `buf breaking` against the base from main passes and `buf lint` passes. Generated code SHALL contain the new symbols in every language `make proto` targets.

#### Scenario: Trust legal contract: Change is backward compatible
- **WHEN** `buf breaking` runs against the base
- **THEN** it exits 0
- **VERIFIED BY**: `buf lint` and `buf breaking` (tasks 1.6)

#### Scenario: Trust legal contract: Wire-breaking edit is rejected
- **WHEN** a scratch copy renumbers one new field and retypes one existing field and `buf breaking` runs
- **THEN** it exits non-zero
- **VERIFIED BY**: `buf breaking` on a mutated scratch copy (tasks 1.6)

#### Scenario: Trust legal contract: Lint passes
- **WHEN** `buf lint` runs over the proto tree
- **THEN** it exits 0
- **VERIFIED BY**: `make contract-lint` (tasks 1.6)

#### Scenario: Trust legal contract: New contract in every generated language
- **WHEN** `make contract-proto` runs and the Go, Python, JVM and TS outputs are searched for `PrivacyService`, `UserErased`, `GetUserObligations`, `GetPayoutObligations`, `CreateKycUploadUrl` and `GetPublicBadges`
- **THEN** each symbol is found in each language
- **VERIFIED BY**: grep over generated output (tasks 2.2)
