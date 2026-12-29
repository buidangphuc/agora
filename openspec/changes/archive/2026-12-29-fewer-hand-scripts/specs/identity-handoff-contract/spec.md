## MODIFIED Requirements

### Requirement: Lint and compatibility gates pass

`buf lint` and `buf breaking --against main` (FILE rules) SHALL exit 0 for the whole proto module after this change, and regeneration SHALL be reproducible. Enforcement and authz tests are owned by the feature slices.

#### Scenario: Lint and breaking pass
- **WHEN** the CI of `contracts` runs
- **THEN** `buf lint` and `buf breaking` both exit 0 with 0 findings
- **VERIFIED BY**: `contracts/wire_gates_test.sh` checks `buf lint` and `buf breaking vs $BASE_REF`

#### Scenario: Regeneration is reproducible
- **WHEN** codegen runs twice in every Go consumer
- **THEN** both runs write the same files with the same content
- **VERIFIED BY**: `contracts/consumer_codegen_test.sh` check `regen-reproducible`
