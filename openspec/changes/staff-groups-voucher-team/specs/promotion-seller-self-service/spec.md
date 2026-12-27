## MODIFIED Requirements

### Requirement: The gateway exposes the seller RPCs without opening the admin RPCs

`gateway` SHALL forward `ListMyCampaigns`, `CancelMyCampaign`, `ListMyShopVouchers` and
`DeactivateMyShopVoucher` to `promotion` with the caller's principal, and SHALL NOT add them to `adminProcedures`.
`ListCampaigns`, `CancelCampaign`, `UpdateCampaign`, `DeactivateVoucher` and `UpdateVoucher` SHALL keep requiring
their staff permission (`campaign.view`, `campaign.edit` or `voucher.edit`) at the edge. IF `promotion` is down, THEN the forwarded call SHALL fail with UNAVAILABLE and
ErrorInfo reason `PROMOTION_UNAVAILABLE`.

#### Scenario: Seller reaches the seller RPCs but not the admin ones
- **WHEN** a seller (listing.write, no staff permission) calls ListMyCampaigns and then the admin ListCampaigns through the gateway
- **THEN** ListMyCampaigns returns OK and ListCampaigns fails with PERMISSION_DENIED
- **VERIFIED BY**: `edge/gateway/internal/edge/promotion_seller_test.go` `TestSellerPromotionForwarders_SellerReachesSellerRPCsNotAdminOnes`

#### Scenario: Promotion down surfaces as unavailable
- **WHEN** `promotion` is stopped and a seller calls ListMyShopVouchers through the gateway
- **THEN** the call fails with UNAVAILABLE and ErrorInfo reason `PROMOTION_UNAVAILABLE`
- **VERIFIED BY**: `edge/gateway/internal/edge/promotion_seller_test.go` `TestPromotionSellerRPCsUnavailable`
