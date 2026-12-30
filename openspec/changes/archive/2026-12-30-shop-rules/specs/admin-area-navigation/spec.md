## ADDED Requirements

### Requirement: The area "Cửa hàng" belongs to the permission of shops

The menu SHALL have the area "Cửa hàng" with the page "Cửa hàng" at `/admin/shops` for holders of `shop.view`.

#### Scenario: Shop area: Menu and start
- **WHEN** a member holds `shop.view` only, and another `voucher.view` only
- **THEN** the first starts on `/admin/shops` and sees one item, and the second is refused there
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `a shop member starts on the shops`
