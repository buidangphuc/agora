# seller-shop-customisation-ui Specification

## Purpose
Defines the branding form on `/seller/shop` where a seller edits the storefront banner, tagline, featured listings and theme.

## Requirements

### Requirement: A seller brands the shop from /seller/shop

`/seller/shop` SHALL show, besides the shop name and the province and ward, a banner uploader, a tagline field (<= 120 characters, no control characters), a featured-listings picker (at most 6, ordered) and a theme choice with exactly `default`, `dark` and `festive`, pre-filled from `GetShop` by the owner id and `ListFeaturedListings`. One Save SHALL call `UpdateShop` at most once with only the changed fields and the version that was read, and `SetFeaturedListings` only when the featured products changed, so that saving one field never clears another. The owner id of the read SHALL come from the session and never from the form. Saving SHALL show the saved values and the toast "Đã lưu thông tin gian hàng". The page SHALL render nothing but the access guard for a principal without `listing.write`.

#### Scenario: Seller shop UI: the form is pre-filled from the storefront
- **WHEN** `/seller/shop` renders for a seller whose shop has banner B, tagline "Hoa tươi mỗi ngày", theme `festive` and featured ids [a, b]
- **THEN** the form shows B as the banner preview, "Hoa tươi mỗi ngày" in the tagline field, the titles of listings a and b in that order, and the theme `festive` selected
- **VERIFIED BY**: `apps/seller/src/features/seller/ShopProfileForm.test.tsx` `is pre-filled with the current storefront`

#### Scenario: Seller shop UI: saving sends the full storefront once
- **WHEN** the seller changes only the tagline and clicks "Lưu thay đổi"
- **THEN** `UpdateShop` is called exactly once with the shop id, the version and the new tagline, and `SetFeaturedListings` is not called
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `updateShopAction keeps unchanged fields`

#### Scenario: Seller shop UI: a tampered seller id is ignored
- **WHEN** the action is invoked with a `sellerId` field of another seller in its input
- **THEN** `UpdateShop` carries no seller id and the foreign id appears in no RPC
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `seller id comes from the session`

#### Scenario: Seller shop UI: a principal without listing.write cannot save
- **WHEN** `updateShopAction` runs with no session, and again with a session lacking `listing.write`
- **THEN** both calls return the error "Bạn cần đăng nhập để cập nhật gian hàng." or the access-denied error respectively and `UpdateShop` and `SetFeaturedListings` are called zero times
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `storefront save refused without scope`

#### Scenario: Seller shop UI: a failed read blocks the save
- **WHEN** the shop or its featured products cannot be read
- **THEN** the page shows "Không tải được hồ sơ gian hàng hiện tại. Vui lòng thử lại." with a way to try again and no form
- **VERIFIED BY**: `apps/seller/src/app/seller/shop/page.test.tsx` `shows no form when the shop or its featured products cannot be read`

#### Scenario: Seller shop UI: a seller brands the shop in the browser and the buyer sees it
- **WHEN** a seller opens `/seller/shop`, uploads a banner, sets tagline "Hoa tươi mỗi ngày", picks two published listings and the theme `dark`, saves, and then reloads `/seller/shop`
- **THEN** the reloaded form shows the same banner, tagline, the two listings in the chosen order and `dark`, and the buyer app shop page shows the tagline "Hoa tươi mỗi ngày"
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/seller_shop_customisation_ui.feature` `Seller shop UI: a seller brands the shop in the browser and the buyer sees it`

### Requirement: The tagline and theme are validated before sending

The form SHALL block submit and show an inline error when the tagline is longer than 120 characters (counted as Unicode code points after trimming) or contains a control character, and when the theme is not one of `default`, `dark`, `festive`. An empty tagline SHALL be valid. The server answer remains authoritative: a refusal of `UpdateShop` or `SetFeaturedListings` SHALL be shown as an alert that names the part that was not saved, with the generic Vietnamese message, and the form SHALL keep the seller's input.

#### Scenario: Seller shop UI: a 120-character tagline is accepted and 121 is refused
- **WHEN** the seller enters a tagline of exactly 120 characters and submits, then enters 121 characters and submits
- **THEN** the first submit calls the action once; the second shows "Tagline tối đa 120 ký tự." and calls the action zero more times
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/shopBranding.test.ts` `tagline boundary at 120`

#### Scenario: Seller shop UI: a control character in the tagline is refused
- **WHEN** the tagline contains a newline or a NUL character and the seller submits
- **THEN** the form shows "Tagline không được chứa ký tự điều khiển." and the action is not called
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/shopBranding.test.ts` `tagline control characters`

#### Scenario: Seller shop UI: an empty tagline clears the tagline only
- **WHEN** the seller empties the tagline of a shop with a banner and featured ids and saves
- **THEN** `UpdateShop` is called with an empty `tagline` and no other field, and the featured products are not written
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `empty tagline keeps other fields`

#### Scenario: Seller shop UI: a server rejection is shown and the input kept
- **WHEN** the save is refused
- **THEN** the form shows an error alert with the generic Vietnamese message, the typed tagline and the chosen featured listings stay in the form, and no success toast appears
- **VERIFIED BY**: `apps/seller/src/features/seller/ShopProfileForm.test.tsx` `server rejection keeps the input`

### Requirement: The banner is uploaded through the listing image bucket

Choosing a banner file SHALL, before any request, accept only `image/jpeg`, `image/png` or `image/webp` of 1 byte to 10 MB. An accepted file SHALL be uploaded by `GetShopImageUploadUrl` of `shop` (with the shop id, the type and the size of the file) and a browser PUT to the returned `uploadUrl`, the preview SHALL show the chosen file, and the returned `imageKey` SHALL be sent as the banner on Save. The seller SHALL be able to remove the banner, which sends an empty banner key. A failed upload SHALL leave the previous banner in place and show an error line.

#### Scenario: Seller shop UI: an accepted banner is uploaded and previewed
- **WHEN** the seller picks a 2 MB `image/png` file
- **THEN** the upload link is asked once with `image/png` and the size of the file, the file is PUT once to the returned `uploadUrl`, and the preview shows the chosen file
- **VERIFIED BY**: `apps/seller/src/features/seller/ShopBannerField.test.tsx` `uploads and previews`

#### Scenario: Seller shop UI: a wrong type or oversize banner is refused before upload
- **WHEN** the seller picks an `application/pdf` file, then an `image/png` of 10 MB + 1 byte, then an empty `image/png`
- **THEN** each shows an error line ("Chỉ chấp nhận ảnh JPEG, PNG hoặc WebP.", "Kích thước file không vượt quá 10MB." and "File ảnh không có dữ liệu." respectively) and no upload link is asked
- **VERIFIED BY**: `apps/seller/src/features/seller/ShopBannerField.test.tsx` `type and size refused`

#### Scenario: Seller shop UI: a file of exactly 10 MB is accepted
- **WHEN** the seller picks an `image/webp` file of exactly 10 MB
- **THEN** one upload link is asked with the size 10485760
- **VERIFIED BY**: `apps/seller/src/features/seller/ShopBannerField.test.tsx` `10 MB boundary accepted`

#### Scenario: Seller shop UI: a failed upload keeps the previous banner
- **WHEN** the presigned PUT answers HTTP 500 for a seller who already has banner B
- **THEN** the preview still shows B, an error line beginning "Upload thất bại" appears and Save still sends B
- **VERIFIED BY**: `apps/seller/src/features/seller/ShopBannerField.test.tsx` `failed upload keeps previous banner`

#### Scenario: Seller shop UI: removing the banner clears it
- **WHEN** the seller clicks "Xóa banner" and saves
- **THEN** `UpdateShop` is called with an empty banner key and no other field
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `remove banner sends empty url`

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

### Requirement: A plan limit on featured listings is named to the seller

When `SetFeaturedListings` fails with RESOURCE_EXHAUSTED and `ErrorInfo.reason` `PLAN_FEATURED_LIMIT`, the save SHALL return an error that says that the featured products were not saved and `Số sản phẩm nổi bật vượt quá giới hạn của gói hiện tại.`. Any other failure of `SetFeaturedListings` SHALL name the same part with the generic Vietnamese message. The message of the server SHALL NOT be shown.

#### Scenario: Seller shop UI: too many featured listings for the plan names the plan limit
- **WHEN** `SetFeaturedListings` answers RESOURCE_EXHAUSTED with reason `PLAN_FEATURED_LIMIT`, then with a reason the app does not know
- **THEN** the first save names the plan limit, "Số sản phẩm nổi bật vượt quá giới hạn của gói hiện tại.", and the second the generic message, each after "Chưa lưu được sản phẩm nổi bật:"
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `names the plan limit on featured listings`
