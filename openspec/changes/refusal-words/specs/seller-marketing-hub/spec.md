## MODIFIED Requirements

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
- **THEN** the message "Flash sale đã bắt đầu hoặc đã hủy nên không sửa hay hủy được. Hãy tải lại trang." is shown and the row refreshes to Đang chạy
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `Cancelling a campaign that started meanwhile is refused: shows the words of the refusal and still revalidates`, `contexts/growth/promotion/internal/flashsale/flashsale_seller_test.go` `TestCancelMyCampaignRefusals_ActiveForeignAndUnknown`

#### Scenario: Another seller's campaign id is denied
- **WHEN** a seller posts the cancel action with a campaign id owned by another seller
- **THEN** the RPC answers PERMISSION_DENIED, the message "Không có quyền hoặc flash sale không tồn tại" is shown, and the campaign is unchanged
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `Another seller's campaign id is denied: message shown and nothing revalidated`; `contexts/growth/promotion/internal/rpc/campaign_seller_test.go` `TestCancelMyCampaignForeign_DeniedLikeAnUnknownId`
