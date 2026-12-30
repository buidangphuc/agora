## MODIFIED Requirements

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
