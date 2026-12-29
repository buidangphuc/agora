## MODIFIED Requirements

### Requirement: Contract is additive, lint-clean and generated in every language

All changes SHALL be additive: no existing field number, name, type or enum value changes. `buf lint` and `buf breaking` SHALL pass against the base commit before the slice commit, and `make proto` SHALL expose the new symbols in the Go, Python, JVM and TS outputs.

#### Scenario: Q7 referral welcome contract: Change is backward compatible
- **WHEN** `buf breaking` runs against the base commit before the slice commit
- **THEN** it exits 0
- **VERIFIED BY**: `buf breaking` (tasks 1.5)

#### Scenario: Q7 referral welcome contract: Lint passes
- **WHEN** `make contract-lint` runs
- **THEN** it exits 0
- **VERIFIED BY**: `make contract-lint` (tasks 1.5)

#### Scenario: Q7 referral welcome contract: Wire-breaking edit is rejected
- **WHEN** `buf breaking` runs on a scratch copy of the proto with one new field renumbered and one existing field retyped
- **THEN** it exits non-zero for both (the mutation is discarded afterwards)
- **VERIFIED BY**: one-off mutation run of `buf breaking` (tasks 1.5)

#### Scenario: Q7 referral welcome contract: New contract in every generated language
- **WHEN** `make contract-proto` has run
- **THEN** each of the Go, Python, JVM and TS outputs contains `UserRegistered`, `ReferralAttributed`, `ReferralRewardReleased`, `VoucherKind`, `ListMyVouchers` and `HasCompletedOrder`
- **VERIFIED BY**: grep over generated outputs after `make contract-proto` (tasks 2.2)
