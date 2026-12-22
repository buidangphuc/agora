## ADDED Requirements

### Requirement: The change is backward compatible and generated

The proto change SHALL be additive: `make -C platform-core lint-proto breaking` SHALL pass against the base commit and a wire-breaking edit SHALL fail it. `make -C platform-core proto` SHALL produce Go, Python, JVM and TS outputs that expose every new RPC and message.

#### Scenario: Seller centre contract: Change is backward compatible
- **WHEN** `make -C platform-core lint-proto breaking` runs on the change before the slice commit
- **THEN** both targets exit 0
- **VERIFIED BY**: `platform-core/packages/proto/wire_gates_test.sh` checks `buf lint` and `buf breaking vs $BASE_REF`

#### Scenario: Seller centre contract: Wire-breaking edit is rejected
- **WHEN** one new field is renumbered in a throwaway copy of the committed change and `make -C platform-core breaking` runs
- **THEN** it exits non-zero, and the mutation is discarded afterwards
- **VERIFIED BY**: `platform-core/packages/proto/wire_gates_test.sh` checks `renumbering FlashSaleCampaign.seller_id`, `renumbering ListMyListingsRequest.statuses`, `renumbering ListMyListingsRequest.query`

#### Scenario: Seller centre contract: New contract in every generated language
- **WHEN** `make -C platform-core proto` completes
- **THEN** the generated Go, Python, JVM and TS outputs each contain `ListMyCampaigns`, `CancelMyCampaign`, `ListMyShopVouchers`, `DeactivateMyShopVoucher`, `AddBundleToCart` and `OrderStatusCount`
- **VERIFIED BY**: `platform-core/packages/proto/wire_gates_test.sh` check `fe-platform api-client`

## REMOVED Requirements

### Requirement: The change is backward compatible, generated and copied to consumers

**Reason**: consumers no longer hold copies of the contract, so there is nothing to compare. The other scenarios stay, under the requirement "The change is backward compatible and generated".

**Migration**: `proto-single-source` "The contract has one source" replaces it. `scripts/repo_doctor.py` rejects a second `.proto` file.
