## ADDED Requirements

### Requirement: Promotion consumers generate from the source

Every unit whose `buf.gen.yaml` lists `platform/promotion/v1` SHALL generate code from the platform-core source that builds.

#### Scenario: Generated code compiles in Go consumers
- **WHEN** `go build ./...` runs in every Go consumer whose `buf.gen.yaml` lists `platform/promotion/v1`, after regeneration
- **THEN** every build exits 0 and the generated client for `VoucherService` exposes `DeactivateVoucher` and `UpdateVoucher`
- **VERIFIED BY**: `platform-core/packages/proto/consumer_codegen_test.sh` check `promotion-builds`

#### Scenario: Generated TypeScript compiles in frontend consumers
- **WHEN** `npm run typecheck` runs in every frontend consumer whose `buf.gen.yaml` lists `platform/promotion/v1`, after regeneration
- **THEN** every run exits 0 and the generated `FlashSaleService` exposes `listCampaigns`, `cancelCampaign` and `updateCampaign`
- **VERIFIED BY**: `platform-core/packages/proto/consumer_codegen_test.sh` check `promotion-builds`

#### Scenario: A promotion consumer without the generated RPCs is rejected
- **WHEN** the generated code of a consumer that lists `platform/promotion/v1` lacks `UpdateVoucher`
- **THEN** the codegen check fails and names the unit and `UpdateVoucher`
- **VERIFIED BY**: `platform-core/packages/proto/consumer_codegen_test.sh` check `promotion-builds: missing symbol rejected`

## REMOVED Requirements

### Requirement: Audit catalogue copies are re-vendored

**Reason**: consumers no longer hold copies of the contract, so there is nothing to compare.

**Migration**: `proto-single-source` "The contract has one source" replaces it. `scripts/repo_doctor.py` rejects a second `.proto` file.

### Requirement: Promotion consumers are regenerated

**Reason**: consumers no longer hold copies of the contract, so there is nothing to compare. The other scenarios stay, under the requirement "Promotion consumers generate from the source".

**Migration**: `proto-single-source` "The contract has one source" replaces it. `scripts/repo_doctor.py` rejects a second `.proto` file.
