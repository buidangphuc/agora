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

### Requirement: Seller cancels a scheduled flash sale

Only rows with status SCHEDULED SHALL offer "Huỷ", which after confirmation calls `FlashSaleService.CancelMyCampaign`
with only the campaign id and then shows the row as Đã huỷ.

#### Scenario: Cancelling a scheduled campaign
- **WHEN** a seller confirms "Huỷ" on a SCHEDULED campaign
- **THEN** the row shows Đã huỷ within 2 s and the campaign never becomes active for buyers
- **VERIFIED BY**: `contexts/growth/promotion/internal/flashsale/flashsale_seller_test.go` `TestCancelMyCampaign_SellerCancelsTheirScheduledCampaign`, `contexts/growth/promotion/internal/store/campaign_seller_test.go` `TestCancelIfScheduledOwnedCancels_SellerCancelsTheirScheduledCampaign`

#### Scenario: Active and ended campaigns offer no cancel control
- **WHEN** a seller views an ACTIVE, an ENDED and a CANCELLED campaign row
- **THEN** none of the three rows has a "Huỷ" control
- **VERIFIED BY**: `apps/seller/src/features/seller/marketing/FlashSaleTab.test.tsx` `Active and ended campaigns offer no cancel control: ACTIVE, ENDED, CANCELLED rows have no Huỷ`

#### Scenario: Cancelling a campaign that started meanwhile is refused
- **WHEN** a seller confirms "Huỷ" on a row that became ACTIVE since the page loaded and the RPC answers FAILED_PRECONDITION
- **THEN** the message "Flash sale đã bắt đầu, không thể huỷ" is shown and the row refreshes to Đang chạy
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `Cancelling a campaign that started meanwhile is refused: shows Flash sale đã bắt đầu, không thể huỷ and still revalidates`, `contexts/growth/promotion/internal/flashsale/flashsale_seller_test.go` `TestCancelMyCampaignRefusals_ActiveForeignAndUnknown`

#### Scenario: Another seller's campaign id is denied
- **WHEN** a seller posts the cancel action with a campaign id owned by another seller
- **THEN** the RPC answers PERMISSION_DENIED, the message "Không có quyền hoặc flash sale không tồn tại" is shown, and the campaign is unchanged
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `Another seller's campaign id is denied: message shown and nothing revalidated`; `contexts/growth/promotion/internal/rpc/campaign_seller_test.go` `TestCancelMyCampaignForeign_DeniedLikeAnUnknownId`
