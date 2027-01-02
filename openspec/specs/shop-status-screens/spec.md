# shop-status-screens Specification

## Purpose
Closing, reopening and suspending a shop as the seller, the buyer and the staff see it.

## Requirements

### Requirement: The owner closes and reopens the shop

`/seller/shop` SHALL show the status of the shop. An active shop SHALL offer "Tạm đóng cửa hàng", which asks for a confirmation that says that the products leave the site, that open orders still have to be handled and that the owner can still buy. A closed one SHALL offer "Mở lại cửa hàng". A suspended one SHALL show "Cửa hàng đang bị tạm dừng" with the reason of staff, and SHALL say that reopening does not lift it. A failed call SHALL show a message and leave the status as it was.

#### Scenario: Shop status: Close and reopen
- **WHEN** the owner closes the shop, cancels once and confirms once, and then reopens
- **THEN** one call closes and one reopens, and a cancelled confirmation does not call; the page shows the new status each time
- **VERIFIED BY**: `apps/seller/src/features/seller/ShopStatusCard.test.tsx` `closes after a confirmation and reopens`

#### Scenario: Shop status: Suspended
- **WHEN** the owner of a suspended shop opens the page
- **THEN** it shows the reason and no button that promises to sell again
- **VERIFIED BY**: `apps/seller/src/features/seller/ShopStatusCard.test.tsx` `shows a suspension with its reason`

### Requirement: The seller app explains what the shop stops

A seller without a shop who opens the page for a new product SHALL be led to open a shop first and SHALL return to the new product afterwards. The refusals `SHOP_REQUIRED` and `SHOP_NOT_SELLING` SHALL have texts of their own on the forms for products and bundles; the second SHALL offer to save as a draft. A listing held with `SHOP_NOT_ACTIVE` SHALL say that the shop is not active, never that the account is restricted, and its form and quick edit SHALL stay open.

#### Scenario: Shop refusals: No shop yet
- **WHEN** a seller without a shop opens the page for a new product and opens a shop there
- **THEN** the form for the shop comes first and the form for the product after it
- **VERIFIED BY**: `apps/seller/src/app/seller/new/page.test.tsx` `asks for a shop before the first product`

#### Scenario: Shop refusals: Texts
- **WHEN** the gateway answers with each of the two reasons
- **THEN** the form shows the text of that reason and keeps what was typed
- **VERIFIED BY**: `apps/seller/src/features/listing/actions.test.ts` `names the shop as the reason of a refusal`

#### Scenario: Shop refusals: A held listing
- **WHEN** the owner opens a listing held with `SHOP_NOT_ACTIVE` and one held with `SELLER_ENFORCEMENT`
- **THEN** the first names the shop and can be edited, the second names the account and is locked
- **VERIFIED BY**: `apps/seller/src/features/listing/ModerationBanner.test.tsx` `names the shop when only the shop holds the listing`

### Requirement: A visitor sees that a shop is not active

The page of a shop that is closed or suspended SHALL show its name and "Cửa hàng hiện không hoạt động", without the reason and without saying which of the two it is, SHALL show no product and SHALL NOT be indexed by search engines. The site map lists a shop only through the sellers of its published listings, which a closed or suspended shop does not have.

#### Scenario: Shop page: Not active
- **WHEN** a visitor opens the page of a closed and of a suspended shop
- **THEN** both show the same text and no reason, and the page has `noindex`, so it is not indexed
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/shop/[id]/page.test.tsx` `says that a shop is not active without a reason`

### Requirement: Staff search and suspend shops

`/admin/shops` SHALL list shops with name, slug, owner, province, status and the reason of a suspension, newest first and paged, with a search by the start of the name or the slug and filters by owner id and status, kept in the address. A holder of `shop.suspend` SHALL see "Tạm dừng", which needs a reason code of the suspension list and, for "Khác", a note of at most 500 characters, and "Bỏ tạm dừng", both confirmed in a dialog; a holder of `shop.view` only SHALL see neither. The server action SHALL ask for `shop.suspend` again. A failed audit SHALL show that nothing was changed.

#### Scenario: Shop list: Search and pages
- **WHEN** staff search by name, filter by "Tạm dừng" and go to the next page
- **THEN** the call holds all three, and the address can be reloaded
- **VERIFIED BY**: `apps/admin/src/app/admin/shops/page.test.tsx` `keeps search, status and cursor in the address`

#### Scenario: Shop list: Suspend
- **WHEN** a member with both permissions suspends without a reason and then with one, and lifts it again
- **THEN** the confirmation is disabled without one and nothing is sent, the others send one call each
- **VERIFIED BY**: `apps/admin/src/features/shops/ShopsView.test.tsx` `asks for a reason before it suspends`

#### Scenario: Shop list: View only
- **WHEN** a member with `shop.view` only opens the page and calls the action
- **THEN** no button is drawn and the action is refused before a call
- **VERIFIED BY**: `apps/admin/src/features/shops/actions.test.ts` `refuses a suspension without shop.suspend`

#### Scenario: Shop list: The team suspends, another team cannot
- **WHEN** a member of a group with `shop.view` and `shop.suspend` suspends a shop on the screen, and a member of a voucher group opens the page and calls the RPC
- **THEN** the product of the shop leaves the search and returns after the suspension is lifted, and the second member sees "Không có quyền" and gets HTTP 403
- **VERIFIED BY**: `e2e/tests/e2e/features/shop/shop_rules.feature` `Shop rules: The shop team suspends a shop`

### Requirement: A checkout does not need the shop service

A checkout, from the product page to a paid order, SHALL pass while `shop` is stopped; the name of the shop SHALL fall back to "Shop #...".

#### Scenario: Shop is down: Checkout
- **WHEN** `shop` is stopped and a buyer opens a product and orders it
- **THEN** the checkout does not fail: the page shows the fallback name and the order is placed
- **VERIFIED BY**: `e2e/tests/e2e/features/ops/shop_down.feature` `Shop is down: A buyer still orders`
