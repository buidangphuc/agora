## MODIFIED Requirements

### Requirement: The seller ads page lists campaigns from the service

`/seller/ads` SHALL list the signed-in seller's ad campaigns from `SponsoredService.ListMyAdCampaigns`, 20 per page
with the page in the URL, each row showing the listing title, bid, budget, spent, remaining budget, impressions,
paid clicks, free clicks and a status label, all money as integer VND. The list SHALL survive a reload and SHALL include a campaign
immediately after it is created. A failed list call SHALL affect only the list.

#### Scenario: Campaigns persist after reload

- **WHEN** a seller who created a campaign with budget 50 000 and bid 1 000 reloads `/seller/ads`
- **THEN** the table shows one row with "₫1.000" bid, "₫50.000" budget, "₫0" spent, "₫50.000" remaining, 0 impressions, 0 paid clicks, 0 free clicks and "Đang chạy"
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/sponsored_campaign_mgmt_test.go` `TestListMyAdCampaignsReturnsOwnNewestFirstWithCounters`; `apps/seller/src/lib/gateway/promotion.contract.test.ts` `listMyAdCampaigns reads a generated ListMyAdCampaignsResponse`; `apps/seller/src/features/seller/AdCampaignTable.columns.test.tsx` `shows every money column and counter`

#### Scenario: Spend and counters come from the service

- **WHEN** a buyer's click has charged the campaign once at bid 1 000 and the seller opens `/seller/ads`
- **THEN** the row shows "₫1.000" spent, "₫49.000" remaining, 1 paid click and at least 1 impression
- **VERIFIED BY**: `contexts/growth/promotion/internal/sponsored/sponsored_click_test.go` `TestRecordClickChargesBidOnce`; `contexts/growth/promotion/internal/rpc/sponsored_campaign_mgmt_test.go` `TestListMyAdCampaignsReturnsOwnNewestFirstWithCounters`; `apps/seller/src/lib/gateway/promotion.contract.test.ts` `listMyAdCampaigns reads a generated ListMyAdCampaignsResponse`; `apps/seller/src/features/seller/AdCampaignTable.columns.test.tsx` `shows every money column and counter`

#### Scenario: Seller with no campaign sees an empty state

- **WHEN** a seller with no campaigns opens `/seller/ads`
- **THEN** the table shows "Chưa có chiến dịch nào" and the create form is still rendered
- **VERIFIED BY**: `apps/seller/src/features/seller/AdCampaignTable.test.tsx` `renders empty state`

#### Scenario: Campaigns are paged at 20

- **WHEN** a seller has 21 campaigns and opens `/seller/ads` and then `/seller/ads?page=2`
- **THEN** the first page shows 20 rows and the second shows 1 row
- **VERIFIED BY**: `apps/seller/src/app/seller/ads/page.test.tsx` `pages campaigns at 20`

#### Scenario: List failure degrades only the list

- **WHEN** `ListMyAdCampaigns` fails with UNAVAILABLE or exceeds the 2 s timeout
- **THEN** the list shows an error alert "Không tải được chiến dịch" with a "Thử lại" link, the create form renders, and the page responds 200
- **VERIFIED BY**: `apps/seller/src/app/seller/ads/page.test.tsx` `list error degrades only the list`

#### Scenario: Guest and non-seller are not authorized to open the page

- **WHEN** an unauthenticated guest (401) opens `/seller/ads`, and separately a signed-in buyer without `listing.write` opens it
- **THEN** the guest is redirected to the login page with `/seller/ads` as the return path, the buyer sees no campaign data, and no `ListMyAdCampaigns` call is made for either
- **VERIFIED BY**: `apps/seller/src/app/seller/ads/page.test.tsx` `non-seller without listing.write sees no data and no list call is made`, `apps/seller/src/app/seller/layout.test.tsx` `uses x-pathname header`
