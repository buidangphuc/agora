## MODIFIED Requirements

### Requirement: Admin lists all campaigns with status filter

`FlashSaleService.ListCampaigns` called by a caller holding `campaign.view` SHALL return campaigns whose derived status is in `statuses` (all campaigns when empty), ordered by `starts_at` descending with ties broken by id, paged by `page` (default 20, max 200), each carrying `status` and `cancelled_at`. Status SHALL be CANCELLED when `cancelled_at` is set, else SCHEDULED before `starts_at`, ACTIVE from `starts_at` until `ends_at`, ENDED after. The response SHALL set `flash_sale_disabled=true` when the flash-sale kill-switch is OFF, and still return the campaigns. `ListActiveCampaigns` SHALL set `flash_sale_disabled=true` with an empty list when the kill-switch is OFF. A caller without `campaign.view` SHALL be refused.

#### Scenario: List filters by status
- **WHEN** an admin calls ListCampaigns with statuses [SCHEDULED] while one scheduled, one active, one ended and one cancelled campaign exist
- **THEN** the response contains exactly the scheduled campaign with `status=CAMPAIGN_STATUS_SCHEDULED`
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/flashsale_campaign_test.go` `TestListCampaignsFiltersByStatus_ListFiltersByStatus`; `contexts/growth/promotion/internal/rpc/campaign_admin_test.go` `TestListCampaignsAdminFilterAndPaging_NonAdminCannotListAllCampaigns`

#### Scenario: List with no filter, newest first
- **WHEN** an admin calls ListCampaigns with empty statuses and campaigns start at T1 < T2 < T3
- **THEN** the response lists T3, T2, T1 in that order, each with a non-UNSPECIFIED status
- **VERIFIED BY**: `promotion` `internal/flashsale` `TestListCampaignsNewestFirstAllStatuses`

#### Scenario: Paging boundary
- **WHEN** an admin calls ListCampaigns with page_size 2 over 3 campaigns and then with the returned cursor
- **THEN** the first page has 2 campaigns and a cursor, the second has 1 campaign and an empty cursor
- **VERIFIED BY**: `promotion` `internal/flashsale` `TestListCampaignsPaging`

#### Scenario: Status derivation at window edges
- **WHEN** the clock equals a campaign's `starts_at`, and later equals its `ends_at`
- **THEN** the status is ACTIVE at `starts_at` and ENDED at `ends_at`
- **VERIFIED BY**: `promotion` `internal/flashsale` `TestCampaignStatusBoundaries`

#### Scenario: Kill-switch off is reported
- **WHEN** the flash-sale kill-switch is OFF and an admin calls ListCampaigns, and anyone calls ListActiveCampaigns
- **THEN** ListCampaigns returns the campaigns with `flash_sale_disabled=true` and ListActiveCampaigns returns zero campaigns with `flash_sale_disabled=true`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/campaign_admin_test.go` `TestListCampaignsReportsTheKillSwitch`

#### Scenario: Non-admin cannot list all campaigns
- **WHEN** a seller or an anonymous caller calls ListCampaigns through the gateway
- **THEN** the call is refused PERMISSION_DENIED for the seller and UNAUTHENTICATED for the anonymous caller, and no campaign is returned
- **VERIFIED BY**: `edge/gateway/internal/edge/promotion_campaigns_test.go` `TestNonAdminCannotListAllCampaigns_BuyerSellerPermissionDenied`; `edge/gateway/internal/edge/promotion_campaigns_test.go` `TestNonAdminCannotListAllCampaigns_AnonymousUnauthenticated`

#### Scenario: Page size clamp
- **WHEN** an admin calls ListCampaigns with page_size 500 over 250 campaigns
- **THEN** the response contains 200 campaigns and a cursor
- **VERIFIED BY**: `promotion` `internal/flashsale` `TestListCampaignsPageSizeClamp`

### Requirement: Admin campaign screens

The admin app `/admin/campaigns` SHALL list every campaign with a status filter (all, scheduled, active, ended, cancelled), paging, a cancel action with a confirmation, and an edit action enabled only for scheduled campaigns. The `/admin/campaigns/new` form SHALL generate one idempotency key per form session and reuse it on every retry of the same submit, SHALL validate price, stock cap and window client-side matching the server rules, and SHALL map ALREADY_EXISTS, INVALID_ARGUMENT, `LISTING_UNAVAILABLE`, `AUDIT_UNAVAILABLE` and `PROMOTION_UNAVAILABLE` to distinct messages, reusing the shared mapping from promotion-admin-vouchers. A `flash_sale_disabled` response SHALL show a banner "flash sale is switched off" instead of an empty-list message. The screens and their server actions SHALL be reachable only by sessions holding the permission `promotion` requires for the RPC: `campaign.view` to read and `campaign.edit` to change.

#### Scenario: Filter and cancel from the list
- **WHEN** an admin opens `/admin/campaigns`, picks the filter "active" and confirms cancel on one row
- **THEN** the row shows status cancelled and the active filter no longer lists it
- **VERIFIED BY**: e2e `features/promo/promotion_admin_campaigns.feature` "Filter and cancel from the list"

#### Scenario: Edit enabled only for scheduled
- **WHEN** an admin views a scheduled row and an ended row
- **THEN** the edit action is enabled on the scheduled row and absent or disabled on the ended row
- **VERIFIED BY**: apps/admin `src/features/campaigns/CampaignRow.test.tsx` "edit only when scheduled"

#### Scenario: Create retry reuses the key
- **WHEN** the create request times out and the admin presses submit again on the same form
- **THEN** the second request carries the same idempotency_key and the list shows one new campaign
- **VERIFIED BY**: `apps/admin/src/features/campaigns/CreateCampaignForm.test.tsx` `create retry reuses the key after a timeout`; `contexts/growth/promotion/internal/store/flashsale_campaign_test.go` `TestCampaignIdempotencyReplayAndMismatch_RetryAfterTimeoutReturnsSameCampaign`

#### Scenario: Server errors map to distinct messages
- **WHEN** create returns ALREADY_EXISTS, INVALID_ARGUMENT for `sale_price`, and UNAVAILABLE with each of `LISTING_UNAVAILABLE`, `AUDIT_UNAVAILABLE` and `PROMOTION_UNAVAILABLE`
- **THEN** five different messages are shown and none contains a raw backend message
- **VERIFIED BY**: apps/admin `src/features/campaigns/domain/campaignMessages.test.ts` "maps each error: five statuses give five different messages"

#### Scenario: Kill-switch banner
- **WHEN** the list response has flash_sale_disabled true
- **THEN** the banner "flash sale is switched off" is visible and the empty-list message is not
- **VERIFIED BY**: apps/admin `src/features/campaigns/CampaignListView.test.tsx` "shows kill-switch banner"

#### Scenario: Non-admin reaches no campaign screen
- **WHEN** a seller or an anonymous visitor opens `/admin/campaigns`
- **THEN** the visitor is redirected to the admin login or shown forbidden and no campaign data is requested
- **VERIFIED BY**: apps/admin `src/app/admin/campaigns/page.test.tsx` "forbids non-admin"

#### Scenario: Admin token without promotion.admin reaches no campaign screen
- **WHEN** a session holding `admin` and `promotion.admin` but no campaign permission opens `/admin/campaigns` or `/admin/campaigns/new`, or runs the create, cancel or update action
- **THEN** the app shows forbidden or returns a failed result and no campaign request is sent
- **VERIFIED BY**: apps/admin `src/app/admin/campaigns/**/page.test.tsx` and `src/features/campaigns/actions.test.ts` "(admin token without promotion.admin)"
