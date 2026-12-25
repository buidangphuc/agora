## ADDED Requirements

### Requirement: The product page names the limit per buyer

The flash-sale banner SHALL show "Tối đa N sản phẩm mỗi người" for a campaign with a limit, and no such text for one without.

#### Scenario: Flash buyer limit: The banner shows the limit
- **WHEN** a visitor opens a listing on a sale with limit 2, and one on a sale without a limit
- **THEN** only the first page shows "Tối đa 2 sản phẩm mỗi người"
- **VERIFIED BY**: `apps/buyer/src/features/listing/LiveFlashSaleStock.limit.test.tsx` `names the limit per buyer only when the campaign has one`
