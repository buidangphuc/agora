## MODIFIED Requirements

### Requirement: Seller deactivates own shop voucher

Each non-deactivated row SHALL offer "Tắt voucher" that, after confirmation in the shared confirm dialog, calls `VoucherService.DeactivateMyShopVoucher`
with only the voucher id and then shows the row as Đã ngừng.

#### Scenario: Deactivating an active voucher
- **WHEN** a seller confirms "Tắt voucher" on an active voucher
- **THEN** the row shows Đã ngừng within 2 s and a buyer cannot apply that code at checkout preview
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_seller_test.go` `TestDeactivateMyShopVoucher_SellerDeactivatesTheirVoucher`, `contexts/growth/promotion/internal/store/voucher_admin_test.go` `TestPostgresVoucherDeactivate_V1`

#### Scenario: Cancelling the confirmation changes nothing
- **WHEN** a seller opens the confirmation and chooses "Hủy"
- **THEN** no RPC is called and the row state is unchanged
- **VERIFIED BY**: `apps/seller/src/features/seller/marketing/VoucherTab.test.tsx` `cancelling the deactivate confirmation calls nothing`

#### Scenario: Deactivating twice is accepted
- **WHEN** a seller deactivates a voucher that is already deactivated, for example from a stale tab
- **THEN** the row shows Đã ngừng and no error is shown
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `deactivating an already deactivated voucher is accepted`

#### Scenario: Another seller's voucher id is denied
- **WHEN** a seller posts the deactivate action with a voucher id owned by another seller
- **THEN** the RPC answers PERMISSION_DENIED, the message "Không có quyền hoặc voucher không tồn tại" is shown, and the voucher stays active
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `Another seller's voucher id is denied: message shown and nothing revalidated`; `contexts/growth/promotion/internal/rpc/voucher_seller_test.go` `TestDeactivateMyShopVoucherNotOwner_DeactivatingAnotherSellersVoucherIsDeniedLikeAnUnknownId`; `edge/gateway/internal/edge/sanitize_test.go` `TestUpstreamErrorMessagesAreSanitisedAtTheEdge`

### Requirement: Seller cancels a scheduled flash sale

Only rows with status SCHEDULED SHALL offer "Hủy flash sale", which after confirmation in the shared confirm dialog calls `FlashSaleService.CancelMyCampaign`
with only the campaign id and then shows the row as Đã hủy.

#### Scenario: Cancelling a scheduled campaign
- **WHEN** a seller confirms "Hủy flash sale" on a SCHEDULED campaign
- **THEN** the row shows Đã hủy within 2 s and the campaign never becomes active for buyers
- **VERIFIED BY**: `contexts/growth/promotion/internal/flashsale/flashsale_seller_test.go` `TestCancelMyCampaign_SellerCancelsTheirScheduledCampaign`, `contexts/growth/promotion/internal/store/campaign_seller_test.go` `TestCancelIfScheduledOwnedCancels_SellerCancelsTheirScheduledCampaign`

#### Scenario: Active and ended campaigns offer no cancel control
- **WHEN** a seller views an ACTIVE, an ENDED and a CANCELLED campaign row
- **THEN** none of the three rows has a "Hủy flash sale" control
- **VERIFIED BY**: `apps/seller/src/features/seller/marketing/FlashSaleTab.test.tsx` `Active and ended campaigns offer no cancel control: ACTIVE, ENDED, CANCELLED rows have no Huỷ`

#### Scenario: Cancelling a campaign that started meanwhile is refused
- **WHEN** a seller confirms "Hủy flash sale" on a row that became ACTIVE since the page loaded and the RPC answers FAILED_PRECONDITION
- **THEN** the message "Flash sale đã bắt đầu hoặc đã hủy nên không sửa hay hủy được. Hãy tải lại trang." is shown and the row refreshes to Đang chạy
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `Cancelling a campaign that started meanwhile is refused: shows the words of the refusal and still revalidates`, `contexts/growth/promotion/internal/flashsale/flashsale_seller_test.go` `TestCancelMyCampaignRefusals_ActiveForeignAndUnknown`

#### Scenario: Another seller's campaign id is denied
- **WHEN** a seller posts the cancel action with a campaign id owned by another seller
- **THEN** the RPC answers PERMISSION_DENIED, the message "Không có quyền hoặc flash sale không tồn tại" is shown, and the campaign is unchanged
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `Another seller's campaign id is denied: message shown and nothing revalidated`; `contexts/growth/promotion/internal/rpc/campaign_seller_test.go` `TestCancelMyCampaignForeign_DeniedLikeAnUnknownId`
