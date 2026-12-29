## MODIFIED Requirements

### Requirement: ShopService is routed, and its staff procedures are gated at the edge

The edge SHALL route every RPC of `ShopService`. `ListShopsForStaff` SHALL need `shop.view` and `SetShopSuspension` `shop.suspend` at the edge. Reads SHALL be repeatable and changes SHALL be sent once.

#### Scenario: Shop edge: Gated
- **WHEN** a visitor and a voucher member call the two staff procedures
- **THEN** they get HTTP 401 and 403 with no upstream call
- **VERIFIED BY**: `edge/gateway/internal/edge/shop_test.go` `TestShopStaffProceduresAreGated`

#### Scenario: Shop edge: A visitor reads
- **WHEN** a visitor calls `GetShop` and `BatchGetShops`
- **THEN** both reach `shop` with `shop.read`, and `CreateShop` is refused by it
- **VERIFIED BY**: `edge/gateway/internal/edge/shop_test.go` `TestAVisitorReadsShops`

#### Scenario: Shop edge: No import
- **WHEN** the descriptor of `ShopService` is read
- **THEN** it has no import RPC and no import message
- **VERIFIED BY**: `contracts/platform/listing/v1/storefront_removed_test.go` `TestImportShopIsGoneFromTheContract`
