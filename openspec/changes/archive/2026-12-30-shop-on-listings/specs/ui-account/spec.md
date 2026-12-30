## MODIFIED Requirements

### Requirement: Following page is URL-tabbed and skeleton-backed

`/account/following` SHALL render a summary `Card` and `Tabs` for "Gian hàng" and "Sản phẩm" selected by
`?tab=shops|items` (default `shops`). Shop cards use `Avatar`, show the name of the shop from `shop` (fallback "Shop #" followed by the first 6
characters of the id only when the name is empty), and link to `/shop/{shop id}`, or with the owner id when there is no shop; products link to
`/listing/{id}`. The product feed SHALL load behind Suspense with a `Skeleton` of the final list height.

#### Scenario: Tab is held in the URL

- **WHEN** a buyer opens `/account/following?tab=items`
- **THEN** the "Sản phẩm" tab is selected (`aria-selected="true"`) on first render without client JS
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/following/page.test.tsx` `?tab=items selects the items tab and renders the feed`

#### Scenario: Shop cards show the real shop name

- **WHEN** a buyer follows a shop named "Cửa hàng Hoa Mai"
- **THEN** the shop card shows "Cửa hàng Hoa Mai" and not "Shop #"
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/following/page.test.tsx` `shop cards show the real shop name and link to the shop`; `apps/buyer/src/lib/gateway/follow.contract.test.ts` `listFollowedSellers reads generated messages`; `apps/buyer/src/lib/gateway/follow.test.ts` `listFollowedSellers resolves names with one batch call`; `contexts/community/engagement/internal/rpc/engagement_test.go` `Follow Seller feed roundtrip`

#### Scenario: Empty shop name falls back

- **WHEN** a followed seller has no shop or its name is empty
- **THEN** its card shows "Shop #" followed by the first 6 characters of the shop id
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/following/page.test.tsx` `an empty shop name falls back to Shop # and the first 6 characters`

#### Scenario: Empty follow list

- **WHEN** the buyer follows no shops
- **THEN** the shops tab shows `Empty` "Bạn chưa theo dõi gian hàng nào." with a "Khám phá gian hàng" action
  linking to `/search`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/following/page.test.tsx` `an empty follow list shows Empty with a link to /search`
