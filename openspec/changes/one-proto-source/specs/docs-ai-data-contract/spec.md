## ADDED Requirements

### Requirement: AI and analytics contract stays wire compatible

`buf lint` and `buf breaking` (FILE) against `origin/main` SHALL pass for `analytics.proto` and `ai.proto`.

#### Scenario: Renumbering is rejected
- **WHEN** an existing field or enum value is renumbered or removed in the source proto
- **THEN** `buf breaking --against '.git#branch=origin/main'` fails and the script exits non-zero
- **VERIFIED BY**: `platform-core/packages/proto/wire_gates_test.sh` check `renumbering GetDemandForecastResponse.generated_at`

## REMOVED Requirements

### Requirement: Vendored consumer copies match the source

**Reason**: consumers no longer hold copies of the contract, so there is nothing to compare. The other scenarios stay, under the requirement "AI and analytics contract stays wire compatible".

**Migration**: `proto-single-source` "The contract has one source" replaces it. `scripts/repo_doctor.py` rejects a second `.proto` file.
