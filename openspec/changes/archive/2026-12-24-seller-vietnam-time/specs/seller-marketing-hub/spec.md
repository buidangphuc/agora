## ADDED Requirements

### Requirement: Marketing times are typed and shown in Vietnam time

The create forms for shop vouchers and flash sales SHALL label their time fields `Bắt đầu (giờ Việt Nam)` and `Kết thúc (giờ Việt Nam)` and SHALL send the typed times as Vietnam time, in any time zone of the browser. Each voucher and flash-sale row SHALL show its start and end with the hour, in Vietnam time.

#### Scenario: Voucher times typed in another time zone are Vietnam time
- **WHEN** a seller whose browser is in America/Los_Angeles creates a shop voucher that starts tomorrow at 08:00
- **THEN** the row of the voucher shows 08:00 of that day and `ListMyShopVouchers` returns the instant 08:00 UTC+7
- **VERIFIED BY**: e2e `seller/seller_marketing_hub.feature::Voucher times typed in another time zone are Vietnam time`

#### Scenario: Flash sale times typed in another time zone are Vietnam time
- **WHEN** a seller whose browser is in America/Los_Angeles submits a flash sale from `2030-11-01T08:00` to `2030-11-02T00:30`
- **THEN** `CreateCampaign` receives 2030-11-01T01:00:00Z and 2030-11-01T17:30:00Z
- **VERIFIED BY**: `apps/seller/src/features/seller/marketing/FlashSaleForm.test.tsx` `sends the typed times as Vietnam time from a browser in another zone`

#### Scenario: A missing or malformed marketing time is refused before any call
- **WHEN** a seller submits a voucher or a flash sale with an empty start and end
- **THEN** the form shows `Chọn thời gian bắt đầu` and `Chọn thời gian kết thúc` and no RPC is called
- **VERIFIED BY**: `apps/seller/src/features/seller/marketing/ShopVoucherForm.test.tsx` `shows the field errors for the time value %j`, `apps/seller/src/features/seller/marketing/FlashSaleForm.test.tsx` `shows the field errors for the time value %j`

#### Scenario: Marketing rows show the hour in Vietnam time
- **WHEN** a voucher or a flash sale runs from 2026-11-01T01:00:00Z to 2026-11-01T17:30:00Z and the browser is in America/Los_Angeles
- **THEN** its row shows `08:00:00 1/11/2026` and `00:30:00 2/11/2026`
- **VERIFIED BY**: `apps/seller/src/features/seller/marketing/VoucherTab.test.tsx` `shows the start and end with the hour in Vietnam time`, `apps/seller/src/features/seller/marketing/FlashSaleTab.test.tsx` `shows the start and end with the hour in Vietnam time`
