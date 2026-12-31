## MODIFIED Requirements

### Requirement: Seller lists own flash sales

The "Flash sale" tab SHALL list only the caller's campaigns through `FlashSaleService.ListMyCampaigns`, one cursor page
(default 20) at a time, with a status filter (Tất cả, Sắp chạy, Đang chạy, Đã kết thúc, Đã huỷ) sent as `statuses`,
each row showing listing title, sale price, status and sold/cap.

#### Scenario: Campaigns are listed with status and sold over cap
- **WHEN** a seller with a SCHEDULED campaign (cap 10) and an ACTIVE campaign (cap 20, sold 5) opens the tab
- **THEN** two rows show Sắp chạy with `0/10` and Đang chạy with `5/20`
- **VERIFIED BY**: `apps/seller/src/lib/gateway/promotion.test.ts` `maps campaign status and sold over cap`

#### Scenario: Hub status filter narrows the list
- **WHEN** a seller selects the filter "Đã huỷ"
- **THEN** the URL contains `status=cancelled`, `ListMyCampaigns` is called with `statuses=[CANCELLED]`, and only cancelled rows are shown
- **VERIFIED BY**: `apps/seller/src/app/seller/marketing/page.test.tsx` `Hub status filter narrows the list: status=cancelled is sent as statuses=[CANCELLED]`

#### Scenario: Other sellers' campaigns are never shown
- **WHEN** seller A opens the tab while seller B owns a campaign
- **THEN** no row for seller B's campaign is shown
- **VERIFIED BY**: `apps/seller/src/lib/gateway/promotion.test.ts` `Other sellers' campaigns are never shown: request has statuses and paging only, no seller id`, `contexts/growth/promotion/internal/rpc/campaign_seller_test.go` `TestListMyCampaignsOwn_SellerSeesOnlyTheirOwnCampaignsWithStatus`

#### Scenario: Principal without listing.write gets no campaigns
- **WHEN** a principal without scope `listing.write` requests the flash sale tab data
- **THEN** access is denied and `ListMyCampaigns` is not called
- **VERIFIED BY**: `apps/seller/src/app/seller/marketing/page.test.tsx` `does not call ListMyCampaigns without listing.write`

#### Scenario: Empty list shows an empty state
- **WHEN** a seller with no campaigns opens the tab
- **THEN** an empty state with a "Tạo flash sale" call to action is shown and no error is shown
- **VERIFIED BY**: `apps/seller/src/app/seller/marketing/page.test.tsx` `Empty list shows an empty state: vouchers`

#### Scenario: Listing title lookup failure does not hide the row
- **WHEN** a campaign's listing title cannot be resolved because the listing service is unavailable
- **THEN** the row is still shown with the listing id in place of the title
- **VERIFIED BY**: `apps/seller/src/features/seller/marketing/FlashSaleTab.test.tsx` `keeps the row with the listing id when the title lookup fails`
