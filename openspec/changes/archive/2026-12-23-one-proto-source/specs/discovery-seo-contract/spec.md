## ADDED Requirements

### Requirement: Contract is additive

The change SHALL pass `buf lint` and `buf breaking` (FILE rules) against `origin/main`.

#### Scenario: Lint and breaking check pass
- **WHEN** `buf lint` and `buf breaking --against` the `origin/main` module run in `platform-core/packages/proto`
- **THEN** both exit 0
- **VERIFIED BY**: `platform-core/packages/proto/wire_gates_test.sh` checks `buf lint` and `buf breaking vs $BASE_REF`

#### Scenario: Renumbering is rejected
- **WHEN** `buf breaking` runs against a scratch copy of the module where `SearchHit.stock` is renumbered
- **THEN** it exits non-zero and names `SearchHit`
- **VERIFIED BY**: `platform-core/packages/proto/wire_gates_test.sh` check `renumbering SearchHit.stock`

## REMOVED Requirements

### Requirement: Contract is additive and consumers are in sync

**Reason**: consumers no longer hold copies of the contract, so there is nothing to compare. The other scenarios stay, under the requirement "Contract is additive".

**Migration**: `proto-single-source` "The contract has one source" replaces it. `scripts/repo_doctor.py` rejects a second `.proto` file.
