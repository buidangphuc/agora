# shop-screens Specification

## Purpose
Where the name of a shop comes from, the address of a shop page, and the screens for opening and editing a shop.

## Requirements

### Requirement: One source for the name of a shop

Every screen and notice that names a shop SHALL take the name from `shop`, by the owner id, with one call for a list. WHEN there is no shop or no answer, a screen SHALL show "Shop #" with the first six characters of the owner id and a notice SHALL carry no name, and neither SHALL show the personal name of the seller. A failed look-up SHALL not break a list, a product page, the cart or the checkout. `ListingService` SHALL have no storefront RPC.

#### Scenario: Shop name: The same everywhere
- **WHEN** a seller renames the shop, and a buyer opens the product page, the shop page and the chat with the seller and gets a message from the seller
- **THEN** page, chat and notice show the new name, and none shows the personal name
- **VERIFIED BY**: `e2e/tests/e2e/features/shop/shop_everywhere.feature` `Shop name: The same everywhere`

#### Scenario: Shop name: No answer
- **WHEN** `shop` does not answer while the cart, the checkout and the product page are drawn
- **THEN** each is complete with the label from the owner id
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/shops.test.ts` `answers with labels when the look-up fails`

#### Scenario: Shop name: A notice of a message
- **WHEN** a seller without a shop, a seller with a shop, and a buyer send a message, and `shop` is down for a fourth
- **THEN** the notices carry no name, the shop, the public name of the buyer, and no name
- **VERIFIED BY**: `contexts/messaging/notification/internal/names/names_test.go` `TestASellerIsNamedByTheShop`

#### Scenario: Shop name: In the chat
- **WHEN** a buyer opens a conversation, and the seller answers live
- **THEN** list, header and messages of the seller show the shop, not the name in the message
- **VERIFIED BY**: `apps/buyer/src/features/chat/ChatView.test.tsx` `names the seller by the shop`

#### Scenario: Shop name: No storefront RPC
- **WHEN** the descriptor of `ListingService` is read
- **THEN** it has no storefront RPC and no storefront message, and it has the two featured RPCs
- **VERIFIED BY**: `contracts/platform/listing/v1/storefront_removed_test.go` `TestTheStorefrontContractIsGone`

### Requirement: A shop page has one address

`/shop/<value>` SHALL accept a shop id, an owner id and a slug. A shop id SHALL draw the page; the other two SHALL lead to the address with the shop id and keep the query, with an HTTP redirect before anything of the page is sent. The canonical address, the sitemap and links from screens that know the shop SHALL use the shop id. WHEN no shop is found, the page SHALL treat the value as an owner id and draw as today. WHEN `shop` does not answer, the page SHALL say so and offer to try again. Products, follow button, chat, rating, badges and bundles SHALL keep using the owner id.

#### Scenario: Shop address: An old share link
- **WHEN** a visitor opens `/shop/<owner id>?sort=price_asc` and then `/shop/<slug>`
- **THEN** both land on `/shop/<shop id>`, the first with its query, and the page shows the name and the products of the shop
- **VERIFIED BY**: `e2e/tests/e2e/features/shop/shop_everywhere.feature` `Shop address: An old share link`

#### Scenario: Shop address: Unknown value
- **WHEN** the value belongs to a seller without a shop
- **THEN** the page shows the label from the id and the products, without a redirect
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/shop/[id]/page.test.tsx` `draws a seller without a shop as before`

#### Scenario: Shop address: No answer
- **WHEN** `shop` does not answer
- **THEN** the page shows a message with a way to try again and does not search with a wrong id
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/shop/[id]/page.test.tsx` `offers to try again when the shop cannot be read`

#### Scenario: Shop address: The redirect comes before the page
- **WHEN** a visitor opens `/shop/<owner id>` or `/shop/<slug>`
- **THEN** the server answers 307 with the address of the shop id, and the page is loaded once
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/shop/[id]/layout.test.tsx` `leads an owner id to the shop id and keeps the query`, `leads a slug to the shop id, also without the path header`, `no loading boundary above the layout sends a page before the redirect`

### Requirement: The seller opens and edits the shop

Onboarding SHALL ask for the name of the shop, province and ward, SHALL say that the ward is not shown to buyers, and SHALL open the shop with the new token after `BecomeSeller`. IF opening fails, THEN the person SHALL stay a seller and land on `/seller/shop` with a message. `/seller/shop` SHALL offer the same form to a seller without a shop, and otherwise SHALL change name, tagline, theme, place and banner through `UpdateShop` with only the changed fields and the version that was read, and the featured products through `SetFeaturedListings`. A changed version SHALL ask to load the page again and lose no input on screen. IF only one of the two saves works, THEN the message SHALL name the part that was not saved.

#### Scenario: Open a shop: In onboarding
- **WHEN** a buyer accepts the terms with a name, a province and a ward
- **THEN** the shop exists with them, and its page shows the name and the province but no ward
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/seller_onboarding_ui.feature` `Open a shop: In onboarding`

#### Scenario: Open a shop: It fails after the terms
- **WHEN** `CreateShop` does not answer
- **THEN** the session is a seller session, `/seller/shop` shows the message and the form, and a second try opens the shop
- **VERIFIED BY**: `apps/seller/src/features/seller/onboarding.test.ts` `sends a seller without a shop to the shop page`

#### Scenario: Edit a shop: Only what changed
- **WHEN** the seller changes the tagline and saves
- **THEN** `UpdateShop` holds the tagline and the version, no banner, name or place, and the featured products are not written
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.shop.test.ts` `sends only the changed fields with the version`

#### Scenario: Edit a shop: Changed elsewhere
- **WHEN** the version is out of date
- **THEN** the form keeps the input and says "Gian hàng vừa được thay đổi ở nơi khác. Hãy tải lại trang."
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.shop.test.ts` `asks to load again when the version is old`

#### Scenario: Edit a shop: One part fails
- **WHEN** the shop is saved and the plan refuses the number of featured products
- **THEN** the message says that the featured products were not saved and names the limit
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.shop.test.ts` `names the part that was not saved`

### Requirement: Every seller of the test data has a shop

The seed and every e2e helper that registers a seller SHALL open a shop for it through one function, except where a scenario is about a seller without a shop.

#### Scenario: Test data: One way to open a shop
- **WHEN** the unit tests of the helpers register a seller through each present entry
- **THEN** each calls `CreateShop` once with the token of the seller, a buyer none, and the entry for a seller without a shop none
- **VERIFIED BY**: `e2e/unit/test_seller_shops.py` `test_every_registered_seller_gets_a_shop`
