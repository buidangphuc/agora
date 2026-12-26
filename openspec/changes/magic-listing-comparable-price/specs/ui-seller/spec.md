## MODIFIED Requirements

### Requirement: Magic Listing is a controlled, non-destructive assist

The Magic Listing control SHALL call `magicListingAction` with the current title and category, show a pending
state (`Button isLoading`, `Spin` in the suggestion card) and render the result as a suggestion `Card` (title,
description, price range) with an "Áp dụng" `Button` per field and "Áp dụng tất cả". Applying SHALL set the
controlled form state; the component SHALL NOT read or write inputs through `document.getElementById` or
inject a default title. A non-empty field SHALL NOT be overwritten unless the seller applies it. On failure an
`Alert` with a retry `Button` and an error toast SHALL show, and the form stays editable.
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
- **THEN** an `Alert` with "Thử lại" and an error toast are shown, and the seller can still submit manually
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `a failure shows an Alert with retry and leaves the form editable`

#### Scenario: A price names the similar products behind it

- **WHEN** a suggestion has a price range from 6 listings
- **THEN** the card shows the range with "Dựa trên 6 sản phẩm tương tự"
- **VERIFIED BY**: `apps/seller/src/features/listing/MagicListingAssist.test.tsx` `names the similar products behind the price`

#### Scenario: Without similar products the form shows no price

- **WHEN** a seller asks for a suggestion for a product that nobody else sells
- **THEN** the card says "Chưa đủ sản phẩm tương tự để gợi ý giá", has no price button, and "Áp dụng tất cả" leaves the price field as it is
- **VERIFIED BY**: `apps/seller/src/features/listing/MagicListingAssist.test.tsx` `says so when there are too few similar products`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_comparable_prices.py` `test_a_price_needs_five_comparable_listings`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_comparable_prices.py` `test_a_listing_that_shares_one_word_does_not_count`
