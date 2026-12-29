## MODIFIED Requirements

### Requirement: The change is backward compatible and generated

The proto change SHALL be additive: `buf lint` and `buf breaking` SHALL pass against the base commit and a wire-breaking edit SHALL fail it. `make contract-proto` SHALL produce Go, Python, JVM and TS outputs that expose every new RPC and message.

#### Scenario: Seller centre contract: Change is backward compatible
- **WHEN** `make contract-lint contract-breaking` runs on the change before the slice commit
- **THEN** both targets exit 0
- **VERIFIED BY**: `contracts/wire_gates_test.sh` checks `buf lint` and `buf breaking vs $BASE_REF`

#### Scenario: Seller centre contract: Wire-breaking edit is rejected
- **WHEN** one new field is renumbered in a throwaway copy of the committed change and `make contract-breaking` runs
- **THEN** it exits non-zero, and the mutation is discarded afterwards
- **VERIFIED BY**: `contracts/wire_gates_test.sh` checks `renumbering FlashSaleCampaign.seller_id`, `renumbering ListMyListingsRequest.statuses`, `renumbering ListMyListingsRequest.query`

#### Scenario: Seller centre contract: New contract in every generated language
- **WHEN** `make contract-proto` completes
- **THEN** the generated Go, Python, JVM and TS outputs each contain `ListMyCampaigns`, `CancelMyCampaign`, `ListMyShopVouchers`, `DeactivateMyShopVoucher`, `AddBundleToCart` and `OrderStatusCount`
- **VERIFIED BY**: `contracts/wire_gates_test.sh` check `web contract`
