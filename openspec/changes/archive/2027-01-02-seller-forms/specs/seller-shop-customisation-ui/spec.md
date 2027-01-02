## MODIFIED Requirements

### Requirement: Featured listings are picked through a server-filtered search

The picker SHALL search the seller's own listings through `ListMyListings` with `statuses = [PUBLISHED]`, the typed `query` (trimmed, <= 100 characters) and a page size of 20, debounced 300 ms, and SHALL NOT walk more than one page per search. It SHALL hold the selection to the featured limit of the seller's plan, with no cap of its own when the plan gives none or cannot be read, show them in order with move-up, move-down and remove controls, and disable the unchosen options at the limit with a line that names it. `listing` decides on save. Search strings SHALL NOT be logged. A featured id whose listing can no longer be loaded SHALL show as "Không còn khả dụng" with a remove control and SHALL still be removable before Save.

#### Scenario: Seller shop UI: search runs on the server with the typed query
- **WHEN** the seller types "áo" in the picker and 300 ms pass
- **THEN** exactly one `ListMyListings` call is made with `statuses = [PUBLISHED]`, `query = "áo"` and `pageSize = 20`, and no `ListMyListings` call carries a non-empty cursor
- **VERIFIED BY**: `apps/seller/src/features/seller/FeaturedListingsPicker.test.tsx` `search is one filtered call`

#### Scenario: Seller shop UI: the seventh featured listing is refused
- **WHEN** 6 listings are selected under a limit of 6 and the seller tries to add another
- **THEN** the option is disabled, the line "Tối đa 6 sản phẩm nổi bật." is shown and the selection stays at 6
- **VERIFIED BY**: `apps/seller/src/features/seller/FeaturedListingsPicker.test.tsx` `cap of six`, `apps/seller/src/features/seller/sellerFormRules.test.tsx` `are held to the number of the plan`, `apps/seller/src/features/seller/sellerFormRules.test.tsx` `have no cap in the form when the plan gives none`

#### Scenario: Seller shop UI: the sixth featured listing is accepted
- **WHEN** 5 listings are selected and the seller adds one more
- **THEN** 6 are selected and Save sends 6 ids in the shown order
- **VERIFIED BY**: `apps/seller/src/features/seller/FeaturedListingsPicker.test.tsx` `sixth accepted`

#### Scenario: Seller shop UI: reordering changes the saved order
- **WHEN** the seller selects a, b, c and moves c up once, then saves
- **THEN** `SetFeaturedListings` receives [a, c, b]
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `featured order is kept`

#### Scenario: Seller shop UI: an already selected listing is not added twice
- **WHEN** listing a is selected and the seller adds a again
- **THEN** the selection still contains a once
- **VERIFIED BY**: `apps/seller/src/features/seller/FeaturedListingsPicker.test.tsx` `no duplicates`

#### Scenario: Seller shop UI: a search failure leaves the selection intact
- **WHEN** `ListMyListings` answers UNAVAILABLE during a search
- **THEN** the picker shows "Không tải được danh sách sản phẩm." with a retry button and the current selection is unchanged
- **VERIFIED BY**: `apps/seller/src/features/seller/FeaturedListingsPicker.test.tsx` `search failure keeps selection`

#### Scenario: Seller shop UI: an unavailable featured listing can be removed
- **WHEN** the shop holds featured id x whose listing is no longer found
- **THEN** the picker shows "Không còn khả dụng" for x with a remove control, and after removing x and saving, `SetFeaturedListings` receives the remaining ids without x
- **VERIFIED BY**: `apps/seller/src/features/seller/FeaturedListingsPicker.test.tsx` `unavailable featured can be removed`

#### Scenario: Seller shop UI: a featured listing of another seller is rejected by the server
- **WHEN** the action sends a featured id that belongs to another seller and `SetFeaturedListings` answers INVALID_ARGUMENT
- **THEN** the form shows the error alert, the featured products of the shop are unchanged, and the buyer shop page shows no listing of the other seller
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/featured_test.go` `TestFeaturedProductsAreRefused`
