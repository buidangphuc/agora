# promotion-seller-self-service Specification

## Purpose
Defines the seller-scoped promotion RPCs that let a seller list and stop their own shop vouchers and flash-sale campaigns, next to the unchanged admin RPCs.

## Requirements

### Requirement: A seller lists their own flash-sale campaigns

`FlashSaleService.ListMyCampaigns` SHALL return only campaigns whose `seller_id` equals the calling principal id,
newest start first, with the derived `status` (SCHEDULED, ACTIVE, ENDED, CANCELLED), `stock_sold` and `stock_cap`,
filtered by `statuses` when given and paged with the offset cursor (default 20, max 200). The request SHALL carry no
seller field. The caller SHALL hold scope `listing.write`; otherwise the call is PERMISSION_DENIED, and an anonymous
caller is UNAUTHENTICATED. Every `CreateCampaign` SHALL store the listing owner as `seller_id`.

#### Scenario: Seller sees only their own campaigns with status
- **WHEN** seller A, who created one SCHEDULED and one ACTIVE campaign, calls ListMyCampaigns while seller B also has a campaign
- **THEN** the response holds exactly A's two campaigns, each with `seller_id` = A, the right status, and `stock_cap`/`stock_sold`, and none of B's
- **VERIFIED BY**: `edge/gateway/internal/edge/promotion_seller_test.go` `TestSellerPromotionForwarders_SellerReachesSellerRPCsNotAdminOnes`; `contexts/growth/promotion/internal/rpc/campaign_seller_test.go` `TestListMyCampaignsOwn_SellerSeesOnlyTheirOwnCampaignsWithStatus`; `contexts/growth/promotion/internal/store/campaign_seller_test.go` `TestListMyCampaignsScopesToSeller_SellerSeesOnlyOwnWithStatus`, `TestCampaignSellerCreateStoresOwner_NewCampaignRecordsListingOwner`

#### Scenario: Status filter narrows the list
- **WHEN** seller A calls ListMyCampaigns with `statuses` = [SCHEDULED]
- **THEN** only A's SCHEDULED campaigns are returned
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/campaign_seller_test.go` `TestListMyCampaignsStatusFilter_StatusFilterNarrowsTheList`, `contexts/growth/promotion/internal/rpc/campaign_seller_test.go` `TestListMyCampaignsStatusFilter_StatusFilterNarrowsTheList`

#### Scenario: Paging boundary at 21 campaigns
- **WHEN** seller A, who has 21 campaigns, calls ListMyCampaigns with `page_size` 20 and then with the returned cursor
- **THEN** the first call returns 20 campaigns and a non-empty `next_cursor`, the second returns 1 campaign and an empty `next_cursor`, with no repeats
- **VERIFIED BY**: `contexts/growth/promotion/internal/flashsale/flashsale_seller_test.go` `TestListMyCampaignsPaging_PagingBoundaryAt21Campaigns`

#### Scenario: Caller without listing.write is denied
- **WHEN** a buyer without scope `listing.write` calls ListMyCampaigns through the gateway
- **THEN** the call fails with PERMISSION_DENIED and no campaign data is returned
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/campaign_seller_test.go` `TestCancelMyCampaignRequiresListingWrite_CallerWithoutListingWriteIsDenied`

#### Scenario: Anonymous caller is rejected
- **WHEN** an anonymous caller calls ListMyCampaigns through the gateway
- **THEN** the call fails with UNAUTHENTICATED
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/campaign_seller_test.go` `TestListMyCampaignsAnonymous`

#### Scenario: A new campaign records the listing owner
- **WHEN** seller A creates a campaign for A's listing, and an admin creates one for seller B's listing
- **THEN** A's campaign has `seller_id` = A and the admin-created campaign has `seller_id` = B, and the admin campaign appears in B's ListMyCampaigns
- **VERIFIED BY**: `contexts/growth/promotion/internal/flashsale/flashsale_seller_test.go` `TestCampaignSellerCreateStoresListingOwner_NewCampaignRecordsListingOwner`

### Requirement: A seller cancels only their own SCHEDULED campaign

`FlashSaleService.CancelMyCampaign` SHALL cancel the campaign with `campaign_id` only when its `seller_id` equals
the calling principal id and its status is SCHEDULED, returning the campaign with status CANCELLED and
`cancelled_at`. A foreign, unknown, empty-`seller_id` or malformed id SHALL return PERMISSION_DENIED with the same
message. A campaign that is ACTIVE or ENDED SHALL return FAILED_PRECONDITION and stay unchanged. A campaign that is
already CANCELLED SHALL return OK unchanged (idempotent). The status check and the write SHALL be one locked
transaction, and no audit event SHALL be written.

#### Scenario: Seller cancels their SCHEDULED campaign
- **WHEN** seller A cancels A's SCHEDULED campaign
- **THEN** the response has status CANCELLED and a `cancelled_at`, ListMyCampaigns shows it CANCELLED, and the listing's flash price is no longer active
- **VERIFIED BY**: `contexts/growth/promotion/internal/flashsale/flashsale_seller_test.go` `TestCancelMyCampaign_SellerCancelsTheirScheduledCampaign`

#### Scenario: Cancelling an ACTIVE campaign is refused
- **WHEN** seller A cancels A's ACTIVE campaign
- **THEN** the call fails with FAILED_PRECONDITION and the campaign stays ACTIVE with `cancelled_at` unset
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/campaign_seller_test.go` `TestCancelMyCampaignActive_CancellingAnActiveCampaignIsRefused`, `contexts/growth/promotion/internal/store/campaign_seller_test.go` `TestCancelIfScheduledOwnedRefusesStarted_CancellingAnActiveCampaignIsRefused`

#### Scenario: Cancelling another seller's campaign is denied like an unknown id
- **WHEN** seller B cancels seller A's campaign, and separately cancels a non-existent campaign id
- **THEN** both calls fail with PERMISSION_DENIED with an identical message, and A's campaign keeps its status
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/campaign_seller_test.go` `TestCancelMyCampaignForeign_DeniedLikeAnUnknownId`, `contexts/growth/promotion/internal/store/campaign_seller_test.go` `TestCancelIfScheduledOwnedNotOwner_ForeignAndUnknownDeniedAlike`

#### Scenario: Cancelling twice is idempotent
- **WHEN** seller A cancels the same SCHEDULED campaign twice
- **THEN** both calls return OK with status CANCELLED and the same `cancelled_at`
- **VERIFIED BY**: `contexts/growth/promotion/internal/flashsale/flashsale_seller_test.go` `TestCancelMyCampaignIdempotent_CancellingTwiceIsIdempotent`

#### Scenario: Campaign starting during the cancel is not cancelled
- **WHEN** a campaign's `starts_at` passes between the seller's page load and the CancelMyCampaign call
- **THEN** the call fails with FAILED_PRECONDITION because the status is evaluated under the row lock at call time
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/campaign_seller_test.go` `TestCancelIfScheduledOwnedBoundary_CampaignStartingDuringTheCancelIsNotCancelled`

#### Scenario: Seller cancellation writes no audit event
- **WHEN** a seller cancels their SCHEDULED campaign while `audit` is stopped
- **THEN** the call returns OK and QueryAuditLog (admin) returns zero `campaign.cancel` events for that campaign id
- **VERIFIED BY**: `contexts/growth/promotion/internal/flashsale/flashsale_seller_test.go` `TestCancelMyCampaignNoAudit_SellerCancellationWritesNoAuditEvent`

#### Scenario: Admin cancel keeps its admin rules
- **WHEN** an admin calls the existing CancelCampaign on a SCHEDULED campaign of any seller
- **THEN** it is cancelled and one `campaign.cancel` audit event is written, as before this change
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/campaign_admin_test.go` `TestCancelCampaignAdminSucceeds_CancelAnEndedOrUnknownCampaign`

### Requirement: A seller lists their own shop vouchers

`VoucherService.ListMyShopVouchers` SHALL return the vouchers with scope SHOP and `seller_id` equal to the calling
principal id, in every state (active, scheduled, ended by date or quota, deactivated), newest first, with `quota`,
`used`, `starts_at`, `ends_at`, `active` and `deactivated_at`, paged with the offset cursor (default 20, max 200).
User-bound vouchers and platform vouchers SHALL NOT appear. The request SHALL carry no seller field. The caller
SHALL hold scope `listing.write`; otherwise PERMISSION_DENIED, and anonymous is UNAUTHENTICATED.

#### Scenario: Seller sees own vouchers of every state
- **WHEN** seller A, who has an active, a deactivated and an expired shop voucher, calls ListMyShopVouchers while seller B also has a shop voucher and a platform voucher exists
- **THEN** the response holds exactly A's three vouchers with `used`/`quota` set, and neither B's nor the platform voucher
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_seller_test.go` `TestListMyShopVouchersOwn_SellerSeesOwnVouchersOfEveryState`, `contexts/growth/promotion/internal/store/voucher_seller_test.go` `TestListMyShopVouchersStore_SellerSeesOwnVouchersOfEveryState`

#### Scenario: Empty list for a seller with no vouchers
- **WHEN** a seller with no shop voucher calls ListMyShopVouchers
- **THEN** the response has zero vouchers and an empty `next_cursor`
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_seller_test.go` `TestListMyShopVouchersEmpty`

#### Scenario: Buyer without listing.write is denied
- **WHEN** a buyer without scope `listing.write` calls ListMyShopVouchers through the gateway
- **THEN** the call fails with PERMISSION_DENIED
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_seller_test.go` `TestDeactivateMyShopVoucherAuthz_BuyerWithoutListingWriteIsDenied`

#### Scenario: Page size above the maximum is capped
- **WHEN** seller A calls ListMyShopVouchers with `page_size` 1000
- **THEN** at most 200 vouchers are returned
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_seller_test.go` `TestListMyShopVouchersPageCap`

### Requirement: A seller deactivates only their own shop voucher

`VoucherService.DeactivateMyShopVoucher` SHALL set `active=false` and keep the first `deactivated_at` for the
voucher with `voucher_id` only when it has scope SHOP and `seller_id` equal to the calling principal id, returning
the voucher. It SHALL be idempotent. A foreign, unknown, platform-scope, user-bound or empty id SHALL return
PERMISSION_DENIED with the same message. No audit event SHALL be written. A deactivated voucher SHALL be refused by
`ValidateAndReserve`, as for the admin path.

#### Scenario: Seller deactivates their voucher
- **WHEN** seller A deactivates A's active shop voucher
- **THEN** the response has `active` = false and a `deactivated_at`, and a buyer applying its code at checkout preview gets `valid` = false
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_seller_test.go` `TestDeactivateMyShopVoucherNotOwner_DeactivatingAnotherSellersVoucherIsDeniedLikeAnUnknownId`, `TestDeactivateMyShopVoucher_SellerDeactivatesTheirVoucher`; `contexts/growth/promotion/internal/rpc/authz_test.go` `TestValidateAndReserveDualMode`; `edge/gateway/internal/edge/promotion_seller_test.go` `TestSellerPromotionForwarders_SellerReachesSellerRPCsNotAdminOnes`

#### Scenario: Deactivating twice keeps the first timestamp
- **WHEN** seller A deactivates the same voucher twice
- **THEN** both calls return OK and `deactivated_at` is identical in both
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_seller_test.go` `TestDeactivateMyShopVoucherIdempotent`

#### Scenario: Deactivating another seller's voucher is denied like an unknown id
- **WHEN** seller B deactivates seller A's shop voucher, and separately a non-existent voucher id
- **THEN** both calls fail with PERMISSION_DENIED with an identical message, and A's voucher stays active
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_seller_test.go` `TestDeactivateMyShopVoucherNotOwner_DeactivatingAnotherSellersVoucherIsDeniedLikeAnUnknownId`

#### Scenario: A platform voucher cannot be deactivated by a seller
- **WHEN** a seller deactivates a platform-scope voucher by its id
- **THEN** the call fails with PERMISSION_DENIED and the voucher stays active
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_seller_test.go` `TestDeactivateMyShopVoucherPlatformScopeDenied`

#### Scenario: Seller deactivation writes no audit event
- **WHEN** a seller deactivates their shop voucher while `audit` is stopped
- **THEN** the call returns OK and QueryAuditLog (admin) returns zero `voucher.deactivate` events for its code
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_seller_test.go` `TestDeactivateMyShopVoucherNoAudit_SellerDeactivationWritesNoAuditEvent`

#### Scenario: Admin deactivate keeps its admin rules
- **WHEN** an admin calls the existing DeactivateVoucher
- **THEN** one `voucher.deactivate` audit event is written first and the voucher is deactivated, as before this change
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_seller_test.go` `TestDeactivateMyShopVoucherAdminRegression_AdminDeactivateKeepsItsAdminRules`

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

### Requirement: Existing campaigns are backfilled with their seller

`promotion backfill-campaign-sellers` SHALL set `seller_id` from `ListingService.GetListing(listing_id).seller_id`
on every campaign whose `seller_id` is `''`, in batches of 100, and SHALL be idempotent: a second run changes no row.
A row whose listing is not found SHALL stay `''` and be counted in the summary; a lookup failure SHALL stop the run
with a non-zero exit, leaving finished batches intact. The column SHALL default to `''`, which means
unassigned.

#### Scenario: Backfill fills old campaigns once
- **WHEN** three campaigns with `seller_id` = '' exist for listings owned by A, A and B, and the subcommand runs twice
- **THEN** after the first run their `seller_id` is A, A and B and the summary reports 3 updated; the second run reports 0 updated and changes no row
- **VERIFIED BY**: `contexts/growth/promotion/internal/app/backfill_test.go` `TestBackfillCampaignSellersIdempotent`

#### Scenario: Deleted listing is left unassigned
- **WHEN** a campaign's listing no longer exists in `listing` and the backfill runs
- **THEN** that campaign keeps `seller_id` = '' and the summary counts it as skipped, and no seller's ListMyCampaigns returns it
- **VERIFIED BY**: `contexts/growth/promotion/internal/app/backfill_test.go` `TestBackfillCampaignSellersSkipsMissingListing`

#### Scenario: Listing down stops the backfill
- **WHEN** `listing` is unavailable during the backfill
- **THEN** the subcommand exits non-zero without changing the current batch, and a re-run after recovery completes
- **VERIFIED BY**: `contexts/growth/promotion/internal/app/backfill_test.go` `TestBackfillCampaignSellersStopsOnLookupFailure`

#### Scenario: A campaign without a seller is unassigned
- **WHEN** a campaign row is inserted without `seller_id`
- **THEN** the insert succeeds and the row has `seller_id` = ''
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/migration_test.go` `TestCampaignWithoutSellerIsUnassigned`
