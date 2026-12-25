## MODIFIED Requirements

### Requirement: Discovery routes show only real data

Discovery routes SHALL display only data returned by the gateway. They SHALL NOT render fabricated ratings,
sold counts, strike-through prices computed from the price, discount badges, flash-sale countdowns or "% sold"
bars, Mall badges or rows derived from title or price, or hard-coded hero/hub figures. A block with no real
data SHALL be hidden; `Empty` is used only where the block is the page's purpose (search results, vouchers).
Features without a backend SHALL be hidden, not simulated. No `localStorage` voucher wallet SHALL exist: saved vouchers
come from `promotion`. The "Bán chạy" sort and the rating filter on `/search` are backed by indexed `sold_count` and `rating_avg`
and are offered.

#### Scenario: No fabricated markers on the home page

- **WHEN** `/` is rendered with listings that have no review, discount or campaign data
- **THEN** the document contains no strike-through price, no "-NN%" badge, no "ĐÃ BÁN" text, no countdown, no
  MALL badge and no star rating
- **VERIFIED BY**: `apps/buyer/src/features/home/blocks.test.tsx` `shows the grid and no fabricated markers on real data`

#### Scenario: Mall is never guessed

- **WHEN** a listing costs more than 5,000,000 or its title contains a brand keyword
- **THEN** its card shows no MALL badge
- **VERIFIED BY**: `apps/buyer/src/features/listing/ListingCard.test.tsx` `shows only the real price and never a MALL badge`

#### Scenario: Unsupported features are hidden

- **WHEN** `/search` and `/vouchers` are rendered
- **THEN** the sort options include "Bán chạy" and the voucher cards read nothing from `localStorage`
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VouchersView.test.tsx` `never touches localStorage`

### Requirement: Vouchers page renders real vouchers with URL tabs

`/vouchers` SHALL render the vouchers returned by `listVouchers()` as `VoucherCard`s (code `Tag`, title,
`Progress` for real used/quota, expiry, "Dùng ngay" link to `/search`, and a save control) under `Tabs` whose selected tab lives in `?type=`
(`all|shipping|fixed|percent`, default `all`). Tab labels SHALL show counts. An empty tab or a failed
`listVouchers()` SHALL render `Empty` with a "Xem sản phẩm" action. The seller-only `VoucherManager` SHALL
remain visible only to principals with scope `listing.write`. The page SHALL have a `loading.tsx` skeleton.

The save control SHALL be a button "Lưu", or "Đã lưu" for a voucher the buyer saved; pressing "Đã lưu" SHALL remove the
save. For a visitor "Lưu" SHALL be a link to the login page that comes back to the same tab. The control SHALL show only
on a voucher that is active, started, not ended, not used up and not bound to a user. A saved card SHALL say that saving
does not hold a use of the voucher.

#### Scenario: Tab state survives reload

- **WHEN** a visitor selects "Freeship" and reloads the page
- **THEN** the URL is `/vouchers?type=shipping` and the Freeship tab is still selected
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VouchersView.test.tsx` `builds tab URLs`, `filters cards by the selected tab and shows counts`

#### Scenario: Empty tab

- **WHEN** a tab has no vouchers
- **THEN** `Empty` is shown with a "Xem sản phẩm" action linking to `/search`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `an empty tab shows Empty inside the list area`

#### Scenario: No voucher save without a backend

- **WHEN** `/vouchers` renders vouchers
- **THEN** the save state comes from `ListMyVouchers` and nothing is read from or written to `localStorage`
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VouchersView.test.tsx` `never touches localStorage`

#### Scenario: Saved vouchers: A buyer saves and removes a voucher

- **WHEN** a signed-in buyer presses "Lưu" on a card and then "Đã lưu"
- **THEN** `SaveVoucher` and then `UnsaveVoucher` run with the voucher id, the button follows each answer, and the saved
  card says "Lưu mã không giữ lượt dùng"
- **VERIFIED BY**: `apps/buyer/src/features/voucher/SaveVoucherButton.test.tsx` `saves and removes the voucher and follows each answer`, `apps/buyer/src/features/voucher/VouchersView.test.tsx` `a saved card says that saving holds no use`

#### Scenario: Saved vouchers: A refused save keeps the button

- **WHEN** the save is refused because the voucher just stopped, or because the buyer has 100 saves
- **THEN** a Vietnamese text says why and the button still reads "Lưu"
- **VERIFIED BY**: `apps/buyer/src/features/voucher/SaveVoucherButton.test.tsx` `a refused save shows the reason and keeps the button`, `apps/buyer/src/features/voucher/actions.test.ts` `each refusal has its own text`

#### Scenario: Saved vouchers: A visitor goes to login and back

- **WHEN** a visitor presses "Lưu" on `/vouchers?type=fixed`
- **THEN** the link leads to `/login` with `returnUrl` `/vouchers?type=fixed`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/vouchers/page.test.tsx` `a visitor gets a login link that comes back to the tab`

#### Scenario: Saved vouchers: A voucher that cannot be used has no save control

- **WHEN** the list has a voucher that is stopped, ended, used up or not started
- **THEN** its card has neither "Lưu" nor "Đã lưu"
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VouchersView.test.tsx` `a voucher that cannot be used has no save control`, `apps/buyer/src/lib/gateway/promotion.test.ts` `a voucher is savable only while it can be used`

#### Scenario: Seller tools are scope gated

- **WHEN** a principal without `listing.write` opens `/vouchers`
- **THEN** `VoucherManager` is not rendered
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/vouchers/page.test.tsx` `Seller visiting the buyer voucher page sees no create form`

#### Scenario: Vouchers grid at 375px

- **WHEN** `/vouchers` is rendered at 375px
- **THEN** voucher cards are one per row and the tabs scroll horizontally without page overflow
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VouchersView.test.tsx` `lays out one column at 375px and two from lg, with scrollable tabs`; `e2e/tests/e2e/features/frontend/account_ui.feature` `No horizontal scroll on mobile`
