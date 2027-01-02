## ADDED Requirements

### Requirement: The listing form carries brand, origin and weight

The listing form, new and edit, SHALL offer the brand as a choice of the `ListBrands` list or a typed name of at most 50 characters, the country of origin as a choice of the codes that `listing` accepts, and the weight in grams as a whole number from 1 to 1,000,000. None is required. Every save MUST send the four values, because `UpdateListing` replaces them.

#### Scenario: The picked attributes are sent

- **WHEN** a seller picks a brand and a country, types a weight and saves
- **THEN** the save carries the brand code, the country code and the grams
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `sends the picked brand, origin and weight`, `apps/seller/src/lib/gateway/listings.test.ts` `%s sends brand, origin and weight`, `apps/seller/src/lib/gateway/listings.test.ts` `maps the attributes of a listing and lists the brands`, `apps/seller/src/features/listing/listingAttributes.test.ts` `passes brand, origin and weight to the update`

#### Scenario: A brand outside the list is sent as text

- **WHEN** a seller chooses "Thương hiệu khác" and types a name
- **THEN** the save carries the typed name and no brand code
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `sends a brand that is not in the list as text`

#### Scenario: An edit keeps the saved attributes

- **WHEN** a seller saves an edited listing without touching its attributes, also when the lists could not be read
- **THEN** the save carries the saved brand, country and weight
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `sends the saved attributes of an edited listing unchanged`

#### Scenario: A weight outside the limit is refused at its field

- **WHEN** a seller types 0, 1.5 or 1000001 grams and saves
- **THEN** the field shows the limit and nothing is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `names the weight %s and sends nothing`, `apps/seller/src/features/listing/listingAttributes.test.ts` `refuses a weight outside the limit before any call`

#### Scenario: The origin list is the list of the service

- **WHEN** the form offers countries of origin
- **THEN** they are the codes that `listing` accepts, with Vietnam first
- **VERIFIED BY**: `apps/seller/src/features/listing/countries.test.ts` `offers exactly the codes the service accepts, Vietnam first`

#### Scenario: A typed brand without a name is refused

- **WHEN** a seller chooses "Thương hiệu khác", leaves the name empty and saves
- **THEN** the name field is marked and nothing is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `requires the name of another brand`

#### Scenario: A weight that is not digits is refused

- **WHEN** a seller types 1e or 1.000 as the weight and saves
- **THEN** the field keeps the text and nothing is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `does not empty or shrink the weight %s`

### Requirement: The listing form shows its limits

The title, the description and a typed brand SHALL show the number of characters against the limit of `FIELD_LIMITS`, and the SKU SHALL take no more than its limit.

#### Scenario: A title over its limit is named

- **WHEN** a seller types a title of 201 characters and saves
- **THEN** the save is refused: the field shows the count and the limit and nothing is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `counts the title and names one over 200 characters`

#### Scenario: The other text fields count

- **WHEN** a seller opens a listing with a description, a typed brand and a variant
- **THEN** the two texts show their counts and the SKU is bounded
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `counts the description and the typed brand and bounds the SKU`

#### Scenario: An SKU with another character is refused

- **WHEN** a seller types "ÁO 01" as the SKU and saves
- **THEN** the SKU is marked and nothing is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `names an SKU with another character and sends nothing`

### Requirement: The listing form writes money with separators

The listing price and the variant price SHALL be typed in a `MoneyField`, which groups the digits, reads the amount back and sends a plain whole number.

#### Scenario: A part of a dong is refused

- **WHEN** a listing holds a variant price that is not whole and the seller saves
- **THEN** the save is refused at that field and no request is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `names a fraction at the variant that has it and sends no request`

#### Scenario: A typed price is grouped

- **WHEN** a seller types a price and a variant price
- **THEN** both are shown grouped and the price is sent as digits
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `groups the price and the variant price and sends plain numbers`

### Requirement: A failed save of the listing form leads to the first wrong field

After a submit that the form or the service refuses for a field, the focus SHALL be on the first wrong field; without a wrong
field it SHALL be on the `Alert` of the refusal.

#### Scenario: The form refuses a field

- **WHEN** a seller submits without a category
- **THEN** the category has the focus
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `moves the focus to the first wrong field of a failed submit`

#### Scenario: The service refuses a field

- **WHEN** the answer of a save names the price
- **THEN** the price has the focus
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `moves the focus to the field the server refused`

#### Scenario: A refusal of the service stands at its field

- **WHEN** the service refuses the brand, the origin, the weight, the price or an SKU
- **THEN** its words stand at that field, for a taken SKU on the variant that has it
- **VERIFIED BY**: `apps/seller/src/features/listing/actions.test.ts` `%s names its field`, `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `puts a taken SKU on its variant`, `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `puts a refused brand on the brand choice`

#### Scenario: A refusal without a field has the focus

- **WHEN** a save is refused without naming a field, or gets no answer
- **THEN** the `Alert` with the words has the focus
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `moves the focus to the refusal that names no field`, `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `shows a save that never answered`

### Requirement: The listing form warns before unsaved work is lost

While the listing form differs from what was last saved, closing the tab or following a link SHALL ask first. The back button is not covered.

#### Scenario: A change makes the form ask

- **WHEN** a seller changes a saved listing and saves it
- **THEN** the form asks before the save and not after it
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `warns only after a change and is quiet after the save`

#### Scenario: A created listing leaves nothing to ask about
- **WHEN** a new listing is created while a variant row that was not sent holds input
- **THEN** closing the tab and following a link of the result ask nothing
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `does not make the form ask after the listing is created`

#### Scenario: A variant row that will not be sent is marked
- **WHEN** a new variant row holds a SKU, a price or stock and no option
- **THEN** the row says before the save that it will not be saved
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `is marked before the save once it holds input`

#### Scenario: Cancel asks

- **WHEN** a seller changes a field and chooses "Hủy"
- **THEN** the form asks before it leaves
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `asks before Hủy drops a change`

#### Scenario: A failed save keeps the warning

- **WHEN** a save is refused
- **THEN** the form still asks
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `keeps warning when the save fails`

#### Scenario: An unsent variant row keeps the warning

- **WHEN** a seller saves an edit while a variant row without an option holds an SKU, a price or a stock
- **THEN** the form still asks
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `keeps asking while an unsent row holds typed values`

### Requirement: The other seller forms keep typed work and lead to the wrong field

The shop profile, voucher, flash sale, ad and combo forms SHALL ask before a link or a closed tab drops typed work, and after a
refused submit SHALL put the focus on the first wrong field.

#### Scenario: Leaving a form with work in it asks first

- **WHEN** a seller types in one of the five forms and closes the tab
- **THEN** the browser is asked to confirm
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `asks before the %s form is left with work in it`

#### Scenario: A refused submit focuses the first wrong field

- **WHEN** a seller submits one of the five forms with a wrong field
- **THEN** that field has the focus
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `of the %s form gets the focus`, `apps/seller/src/features/seller/sellerFormRules.test.tsx` `of the shop profile form gets the focus`

### Requirement: The other seller forms write money and limits by one rule

Every money field of these forms SHALL be a `MoneyField`. A voucher code SHALL be 3 to 32 letters and digits, a percent a whole
number from 1 to 100, and the lengths SHALL come from `FIELD_LIMITS` with a counter.

#### Scenario: A typed amount is grouped

- **WHEN** a seller types 1500000 in a money field
- **THEN** it shows 1.500.000
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `groups the digits of the money field %#`

#### Scenario: A wrong code or percent is named before any call

- **WHEN** a seller submits the code "a b" with 10.5 percent
- **THEN** both fields are named and nothing is sent
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `refuses a voucher code with another character and a part percent`

#### Scenario: A combo name over its limit is named

- **WHEN** a seller types a combo name of 121 characters and submits
- **THEN** the field shows the count and the limit
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `refuses a combo name over its limit and counts it`, `apps/seller/src/features/seller/sellerFormRules.test.tsx` `counts the tagline`

### Requirement: A failure of a seller form is shown once

A refused save SHALL stand in an `Alert` or at its field, without an error toast. A success SHALL be confirmed once. The text of
a thrown upload error and an HTTP status SHALL NOT be shown.

#### Scenario: A refused save has no toast

- **WHEN** saving the shop profile is refused
- **THEN** the words stand in the form and no error toast appears
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `shows a refused save once, where the seller decided`

#### Scenario: A created voucher is confirmed

- **WHEN** a seller creates a voucher
- **THEN** a success toast says so
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `confirms a created voucher`

#### Scenario: A thrown upload error has one text

- **WHEN** an upload throws
- **THEN** the field says "Tải tệp thất bại, vui lòng thử lại."
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `never shows the text of a thrown upload error`

#### Scenario: A refused bulk send has no toast
- **WHEN** the bulk send of orders is refused, or some of its orders cannot be sent
- **THEN** the dialog or the result list says so and no error toast appears
- **VERIFIED BY**: `apps/seller/src/features/seller/BulkShipModal.test.tsx` `keeps a refused send in the dialog, without a toast`, `apps/seller/src/features/seller/BulkShipModal.test.tsx` `failed rows stay selected`

#### Scenario: A failed mark-all has no toast
- **WHEN** marking all notifications as read fails
- **THEN** a message stands above the list and no error toast appears
- **VERIFIED BY**: `apps/seller/src/features/seller/NotificationList.test.tsx` `shows why a mark of all failed`

### Requirement: The overview links to the product list

The quick actions of `/seller` SHALL link to the product list.

#### Scenario: The product list is one tap away

- **WHEN** a seller opens the overview
- **THEN** a quick action links to `/seller/products`, so it is reached without the menu
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `link to the product list`

## MODIFIED Requirements

### Requirement: Deleting a listing uses a confirm Modal with pending and toast feedback

The row action "Xoá" SHALL open a `Modal` (`role="dialog"`, `aria-labelledby`) naming the listing and stating
the action cannot be undone, with a cancel `Button` and a danger confirm `Button`. While `deleteListingAction`
is pending the confirm button SHALL be `isLoading` and disabled, and the cancel/close controls disabled. On
`{ ok: true }` the Modal closes, the row disappears (`revalidatePath("/seller")`) and a success toast shows;
on `{ ok: false, error }` the Modal stays open with an `Alert` and no toast. The native `confirm()` SHALL
NOT be used.

#### Scenario: Delete requires confirmation

- **WHEN** the seller activates "Xoá" on a row
- **THEN** a Modal opens focused on the cancel button and the listing is not deleted until the seller confirms
- **VERIFIED BY**: `apps/seller/src/features/listing/DeleteListingModal.test.tsx` `asks for confirmation, focused on Cancel, and deletes nothing yet`

#### Scenario: Confirm shows pending then success

- **WHEN** the seller confirms deletion
- **THEN** the confirm button shows a spinner and is disabled, and after success the Modal closes, a success
  toast appears and the row is gone from the table
- **VERIFIED BY**: `apps/seller/src/features/listing/DeleteListingModal.test.tsx` `shows pending then closes with a success toast`

#### Scenario: Failed delete keeps the Modal open

- **WHEN** `deleteListingAction` returns `{ ok: false, error }`
- **THEN** the Modal stays open, shows the error in an `Alert` without a toast and the confirm button is enabled
  again
- **VERIFIED BY**: `apps/seller/src/features/listing/DeleteListingModal.test.tsx` `keeps the Modal open with an Alert and error toast on failure`

### Requirement: The listing studio is a validated, pending-aware form

`/seller/new` and `/seller/[id]/edit` SHALL render `ListingForm` as a Basic/Advanced Form of `Card` sections
(basic info, media, price and stock, variants, status) built from `FormItem` with `Input`, `Select` and `Radio`.
Required fields (title, price > 0, stock >= 0, category) SHALL show an inline `FormItem` error after blur or
submit and server-side `SellState` errors on the matching field. Submit SHALL set the primary `Button`
`isLoading` and disable all sections' controls until the action settles, and SHALL show a success toast (and a
`Result` link to the listing on create) or an error `Alert` without a toast. A saved edit is confirmed by the toast alone; an edit that ends pending review shows "Tin đăng đã được gửi và đang chờ kiểm duyệt." in an `Alert` by the save button instead, without a toast. The hidden `imageKeys` and `variants`
inputs and `saveListingAction` contract are unchanged. `/seller/[id]/edit` for a listing the principal does not
own SHALL show a 403 `Result`, whatever rights the caller holds; an unknown id SHALL show `not-found.tsx`.

#### Scenario: Required field error is announced

- **WHEN** the seller submits the form with an empty title
- **THEN** the title `FormItem` shows an error linked by `aria-describedby`, the Input has
  `aria-invalid="true"`, and no request is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `announces a missing title and sends no request`

#### Scenario: Submit is pending and non-repeatable

- **WHEN** the seller submits a valid form
- **THEN** the submit `Button` shows a spinner with unchanged width, is disabled so a second click does
  nothing, and on success a toast "Đã lưu" appears
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `is pending and non-repeatable, then toasts and shows the success Result`

#### Scenario: Create succeeds and the listing appears in the seller's list

- **WHEN** the seller creates a listing with valid data
- **THEN** a success state offers "Xem danh sách" and the new listing appears on `/seller`
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `is pending and non-repeatable, then toasts and shows the success Result`

#### Scenario: Server error is surfaced

- **WHEN** `saveListingAction` returns `{ ok: false, message }`
- **THEN** an `Alert` at the top of the form shows the message, no toast appears, the entered values are
  preserved and the submit button is enabled
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `surfaces a server error, keeps the values and re-enables submit`

#### Scenario: Editing someone else's listing is refused

- **WHEN** a seller or an admin opens `/seller/<id>/edit` of a listing owned by another seller
- **THEN** a 403 `Result` with a link back to `/seller` is shown and the form is not rendered
- **VERIFIED BY**: `apps/seller/src/app/seller/studio.test.tsx` `shows a 403 Result and no form for someone else's listing`, `apps/seller/src/app/seller/studio.test.tsx` `an admin may not edit the listing of somebody else`

### Requirement: Magic Listing is a controlled, non-destructive assist

The Magic Listing control SHALL call `magicListingAction` with the current title and category, show a pending
state (`Button isLoading`, `Spin` in the suggestion card) and render the result as a suggestion `Card` (title,
description, price range) with an "Áp dụng" `Button` per field and "Áp dụng tất cả". Applying SHALL set the
controlled form state; the component SHALL NOT read or write inputs through `document.getElementById` or
inject a default title. A non-empty field SHALL NOT be overwritten unless the seller applies it. On failure an
`Alert` with a retry `Button` SHALL show, without a toast, and the form stays editable.
A suggested price SHALL name the number of similar products it comes from. Without a suggested price the card SHALL say that
there are too few similar products and SHALL offer no price to apply.

#### Scenario: Suggestions are applied only on request

- **WHEN** the seller has typed a title and a description and runs Magic Listing
- **THEN** a suggestion card appears and the typed values are unchanged until the seller activates "Áp dụng"
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `applies suggestions only on request`

#### Scenario: Apply fills the controlled fields

- **WHEN** the seller activates "Áp dụng tất cả"
- **THEN** title, description and price fields show the suggestion values and submit sends them
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `submits the applied suggestion values`, `apps/seller/src/features/listing/ListingForm.test.tsx` `Áp dụng tất cả fills title, description and price`

#### Scenario: Magic Listing failure is recoverable

- **WHEN** `magicListingAction` returns `{ ok: false, error }`
- **THEN** an `Alert` with "Thử lại" is shown without a toast, and the seller can still submit manually
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `a failure shows an Alert with retry and leaves the form editable`

#### Scenario: A price names the similar products behind it

- **WHEN** a suggestion has a price range from 6 listings
- **THEN** the card shows the range with "Dựa trên 6 sản phẩm tương tự"
- **VERIFIED BY**: `apps/seller/src/features/listing/MagicListingAssist.test.tsx` `names the similar products behind the price`

#### Scenario: Without similar products the form shows no price

- **WHEN** a seller asks for a suggestion for a product that nobody else sells
- **THEN** the card says "Chưa đủ sản phẩm tương tự để gợi ý giá", has no price button, and "Áp dụng tất cả" leaves the price field as it is
- **VERIFIED BY**: `apps/seller/src/features/listing/MagicListingAssist.test.tsx` `says so when there are too few similar products`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_comparable_prices.py` `test_a_price_needs_five_comparable_listings`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_comparable_prices.py` `test_a_listing_that_shares_one_word_does_not_count`

### Requirement: Wallet, plans, ads and bundles use Server Actions with the shared mutation contract

`/seller/wallet`, `/seller/plans`, `/seller/ads` and `/seller/bundles` SHALL be server pages composed of
`Statistic`, `Card`, `Table`, `Pagination` and `FormItem`-based forms. Payout, subscribe, cancel-subscription,
create-ad-campaign and create-bundle SHALL be Server Actions returning `{ ok: boolean; error?: string; data?: T }`
that call `revalidatePath` for their route; their client buttons SHALL show a pending state, be disabled while
pending and when the action is not applicable (zero balance, current plan, fewer than 2 bundle items), and show a
success toast. A refused ad campaign or combo SHALL be shown in an `Alert` without a toast; payout, subscribe and cancel-subscription SHALL show an error toast. Payout SHALL require a confirm `Modal` that asks for the bank, the account number and the account name and calls
`RequestPayout`; subscribe and cancel-subscription SHALL require a
confirm `Modal` that states the charge or the period end. Plans SHALL mark the current plan with a `Tag`.

#### Scenario: Payout confirms, pends and toasts

- **WHEN** a seller with a positive balance activates "Rút tiền", enters the bank details and confirms
- **THEN** the confirm button is pending then disabled, a success toast appears and the balance and ledger
  refresh
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `asks for confirmation first, then pends and toasts`; `contexts/payment/payment/internal/store/payout_tx_test.go` `TestRequestPayoutTxConcurrentSameKeyDebitsOnce`; `apps/seller/src/features/seller/actions.test.ts` `returns ok and revalidates the wallet`

#### Scenario: Payout is disabled without balance

- **WHEN** the balance is 0
- **THEN** the payout `Button` is disabled with `aria-disabled="true"` and explains why
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `is disabled with an explanation when the balance is 0`, `apps/seller/src/app/seller/accounts.test.tsx` `disables payout at zero balance`

#### Scenario: Current plan cannot be re-subscribed

- **WHEN** the seller views `/seller/plans`
- **THEN** the current plan shows a "Gói hiện tại" `Tag` and a disabled button, other plans show an enabled
  "Nâng cấp" button above the current tier and an enabled "Hạ gói" button below it
- **VERIFIED BY**: `apps/seller/src/features/seller/SubscribeButton.test.tsx` `current plan cannot be re-subscribed: disabled Gói hiện tại button`, `apps/seller/src/app/seller/plans/page.test.tsx` `treats a missing subscription as FREE`

#### Scenario: Action errors use the error field

- **WHEN** `createBundleAction` returns `{ ok: false, error: "Chọn ít nhất 2 sản phẩm cho combo." }`
- **THEN** the field or an `Alert` shows that message and no toast appears
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerForms.test.tsx` `shows the server error in an Alert`, `apps/seller/src/features/seller/SellerForms.test.tsx` `shows the field error, and sends nothing when fewer than 2 are picked`

#### Scenario: Bundle creation succeeds

- **WHEN** the seller creates a valid bundle
- **THEN** a success toast appears, the form resets and the bundle appears in the list after revalidation
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerForms.test.tsx` `creates a bundle: pending, success toast, form reset`

### Requirement: The campaign form enforces the minimum bid

The create form SHALL reject a per-click bid below the lowest bid, or above the highest bid or budget, that `ListMyAdCampaigns`
names, and a budget below the bid, with a field error and without a call; a bid of exactly the lowest bid SHALL be accepted. No
bid limit SHALL be typed in the app. `createAdCampaignAction` SHALL leave the limits to `promotion` and show its refusal.

#### Scenario: Bid below minimum is rejected

- **WHEN** promotion names a lowest bid of 500 and the seller submits a campaign with bid 499
- **THEN** the field error names the lowest bid and no `CreateAdCampaign` call is made
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerForms.test.tsx` `rejects bid below 500`, `apps/seller/src/features/seller/sellerFormRules.test.tsx` `takes the lowest bid from promotion`, `apps/seller/src/features/seller/actions.test.ts` `leaves the lowest bid to promotion (Bid below minimum is rejected)`

#### Scenario: Bid of exactly 500 is accepted

- **WHEN** the seller submits a campaign with bid 500 and budget 5 000
- **THEN** the campaign is created and appears in the list as "Đang chạy" with "500đ" bid
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerForms.test.tsx` `accepts bid of exactly 500 and keeps no client-only list (Bid of exactly 500 is accepted)`

#### Scenario: Ad form: budget below the bid is rejected

- **WHEN** the seller submits bid 1 000 and budget 800
- **THEN** the field error "Ngân sách phải lớn hơn hoặc bằng giá thầu." is shown and no call is made
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerForms.test.tsx` `rejects budget below bid`

### Requirement: A typed dong amount is sent exactly or refused

The listing price, the variant price, the combo price, the ad budget and the bid SHALL be whole numbers of dong that a
JavaScript number holds exactly. The listing price and the variant price SHALL be at most 1,000,000,000,000. The money fields of the forms SHALL take digits only; the listing form SHALL name a variant price that is not whole, and `saveListingAction`, `createBundleAction` and `createAdCampaignAction` SHALL refuse it with a message before
any call. No amount SHALL be cut or rounded. A variant without its own price SHALL be sent with 0, which means the price of the
listing.

#### Scenario: A fraction is refused before any call

- **WHEN** a seller submits 500.4, 500.5, 29990.9 or 9007199254740993 as any of these amounts
- **THEN** the action returns `ok: false` with a message and the service gets no request
- **VERIFIED BY**: `apps/seller/src/features/seller/amounts.property.test.ts` `%s is refused with a message and nothing is sent`, `apps/seller/src/features/seller/amounts.property.test.ts` `any typed amount is sent exactly or refused`

#### Scenario: A whole amount is sent unchanged

- **WHEN** a seller submits 500, 501, 29999 or 29990001 as any of these amounts, 1000000000000 as a listing or variant price, or 9007199254740991 as any other of them
- **THEN** the request holds exactly that amount
- **VERIFIED BY**: `apps/seller/src/features/seller/amounts.property.test.ts` `%s is sent unchanged`

#### Scenario: The form names the field with the fraction

- **WHEN** a listing holds a second variant that costs 1000.5, or the combo or ad rules get 100.5, a budget of 5000.5 and a bid of 500.5
- **THEN** the message is on that field, the other variant has no error, and no request is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `names a fraction at the variant that has it and sends no request`, `apps/seller/src/features/seller/SellerForms.test.tsx` `names a fraction in the combo price and sends nothing`, `apps/seller/src/features/seller/SellerForms.test.tsx` `names a fraction in the ad budget and in the bid and sends nothing`

### Requirement: A seller can pause and resume a campaign

Each campaign row SHALL offer "Tạm dừng" when the status is ACTIVE and "Tiếp tục" when it is PAUSED, calling
`PauseAdCampaign` or `ResumeAdCampaign` through a Server Action that returns `{ ok, error?, data? }`, shows a
pending state, is disabled while pending, toasts a success, shows a refusal in an `Alert` and refreshes the row from the service response. A
campaign in `PAUSED_BUDGET` SHALL show "Hết ngân sách" with the resume button disabled, and an ENDED campaign
SHALL show no action. A campaign of another seller SHALL NOT be actionable: the service returns NOT_FOUND and the
UI reports "Không tìm thấy chiến dịch.".

#### Scenario: Pause an active campaign

- **WHEN** the seller activates "Tạm dừng" on an ACTIVE campaign
- **THEN** the row status becomes "Tạm dừng" and the button becomes "Tiếp tục", still so after reload, and the campaign is no longer served to buyers
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/seller_ads_ui.feature` `Pause an active campaign`

#### Scenario: Resume a paused campaign

- **WHEN** the seller activates "Tiếp tục" on a PAUSED campaign whose remaining budget is at least its bid
- **THEN** the row status becomes "Đang chạy" and the button becomes "Tạm dừng", still so after reload
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/seller_ads_ui.feature` `Pause an active campaign`

#### Scenario: Budget-exhausted campaign cannot resume

- **WHEN** a campaign has spent so that remaining budget (400đ) is below its bid (500đ or more) and the seller opens `/seller/ads`
- **THEN** the row shows "Hết ngân sách" and the resume button is disabled, and if the action is still forced an `Alert` reads "Ngân sách còn lại thấp hơn giá thầu, không thể tiếp tục chạy." and the status is unchanged
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `resume maps FAILED_PRECONDITION to the budget message`

#### Scenario: Ended campaign has no action

- **WHEN** a campaign has status ENDED
- **THEN** its row shows "Đã kết thúc" and neither "Tạm dừng" nor "Tiếp tục" is rendered
- **VERIFIED BY**: `apps/seller/src/features/seller/AdCampaignTable.test.tsx` `ended row has no action`

#### Scenario: Double click issues one call

- **WHEN** the seller double-clicks "Tạm dừng"
- **THEN** the button is disabled after the first click and exactly one `PauseAdCampaign` call is made
- **VERIFIED BY**: `apps/seller/src/features/seller/AdCampaignTable.test.tsx` `double click pauses once`

#### Scenario: Another seller's campaign is not found

- **WHEN** seller B submits Pause or Resume with the id of seller A's campaign
- **THEN** the action returns `ok: false` with "Không tìm thấy chiến dịch.", A's campaign is unchanged, and B's list does not contain it
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/sponsored_campaign_mgmt_test.go` `TestPauseAdCampaignOtherSellerNotFound`, `contexts/growth/promotion/internal/rpc/sponsored_campaign_mgmt_test.go` `TestResumeAdCampaignOtherSellerNotFound`
