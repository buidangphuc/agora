## ADDED Requirements

### Requirement: The flash-sale banner never invents a sold-out sale

The live flash-sale banner of the PDP SHALL show the remaining stock that the promotion service reported last. When a stock
lookup fails, the banner SHALL keep the last known count and SHALL ask again at the next poll. It SHALL show "ĐÃ BÁN HẾT" only
when the campaign of the page or a successful lookup says that nothing is left.

#### Scenario: A failed lookup keeps the last known stock

- **WHEN** a lookup reports 6 of 10 left and the next lookup fails
- **THEN** the banner still shows "Còn 6 sản phẩm" and not "ĐÃ BÁN HẾT", and a later successful lookup of 5 shows "Còn 5 sản phẩm"
- **VERIFIED BY**: `apps/buyer/src/features/listing/LiveFlashSaleStock.test.tsx` `keeps the last known stock while the lookup fails and recovers after it`, `apps/buyer/src/features/listing/LiveFlashSaleStock.test.tsx` `keeps the stock of the page when the first lookup fails`

#### Scenario: A reported zero is sold out

- **WHEN** a lookup reports 0 left
- **THEN** the banner shows "ĐÃ BÁN HẾT" and "Còn 0 sản phẩm"
- **VERIFIED BY**: `apps/buyer/src/features/listing/LiveFlashSaleStock.test.tsx` `shows sold out when the service reports no stock left`
