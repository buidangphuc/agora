## MODIFIED Requirements

### Requirement: Magic Listing fills the seller form through the gateway

The system SHALL let a seller on `/seller/new`, after entering a title, trigger "AI Tạo Mô Tả"
to fill the description from `ai` (`platform.ai.v1.AIService/MagicListing`) via the gateway, with a suggested category when
the title or the choice of the seller gives one, and a price range when similar listings give one.

`category_hint` and `suggested_category_id` SHALL be ids of the categories of `listing`. A chosen category SHALL select the title
template, and the description SHALL show its Vietnamese name and never its id. Without a chosen category, `ai` SHALL infer one
from whole words of the title. An unknown or missing category SHALL give an empty `suggested_category_id` and no category line.

#### Scenario: Seller generates a listing description

- **WHEN** a logged-in seller enters a title and clicks the AI generate button on the
  new-listing form
- **THEN** the description is filled from ai via the gateway (not a hardcoded template)
- **VERIFIED BY**: `e2e/tests/e2e/features/ai/magic_listing.feature` `AI fills the listing description`

#### Scenario: A chosen category is shown by its name

- **WHEN** a seller chooses `cat-electronics` and asks for a suggestion
- **THEN** the title uses the electronics template and the description has the line "Ngành hàng: Điện tử & Công nghệ" and no `cat-electronics`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_magic_listing.py` `test_a_chosen_category_is_shown_by_its_name`

#### Scenario: A title is read by whole words

- **WHEN** a seller without a category types "Tai nghe cao cấp", "Kem chống nắng Anessa" or "Máy hút bụi cao cấp"
- **THEN** the category is `cat-electronics`, `cat-beauty` or empty
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_magic_listing.py` `test_a_title_is_read_by_whole_words`

#### Scenario: An unknown category stays empty

- **WHEN** the request has a category id that `listing` does not have
- **THEN** `suggested_category_id` is empty and the description has no category line
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_magic_listing.py` `test_an_unknown_category_is_left_out`

#### Scenario: A price of another category is not suggested

- **WHEN** a seller chooses `cat-appliances` for "Áo phủ máy giặt"
- **THEN** similar listings are looked up only in `cat-appliances`, and without any both suggested prices are 0
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_magic_listing.py` `test_a_price_of_another_category_is_not_suggested`

#### Scenario: ai and listing have the same categories

- **WHEN** the category table of `listing` and the list of `ai` are compared with `contracts/testdata/categories.json`
- **THEN** all three hold the same ids and names
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/category_contract_pg_test.go` `TestIT_CategoriesAreThoseOfTheSharedList`, `contexts/ai/ai/tests/unit/modules/ai_assistant/test_categories.py` `test_the_categories_are_those_of_the_listing_service`

## ADDED Requirements

### Requirement: Magic Listing takes the price from comparable listings

`MagicListing` SHALL suggest a price only from published listings in VND of other sellers. It SHALL search with the title hint by
words, in the chosen or inferred category when there is one, and read at most 40 results. A result SHALL count only when its
title has at least half of the words of the hint, compared without accents. At most 2 listings of one seller SHALL count. With at
least 5 prices it SHALL return their 25th and 75th percentile, rounded to 1,000 VND, and their number in `comparable_count`; with
fewer it SHALL return both prices as 0. It SHALL never return a fixed price for a word of the title. A failed or slow search or
listing read SHALL give no price and SHALL NOT fail the call or delay it beyond the two read timeouts of the assistant.

#### Scenario: The price comes from similar listings of other sellers
- **GIVEN** three sellers have two published listings each with the same words in the title
- **WHEN** a fourth seller asks for a suggestion with those words
- **THEN** the price range lies inside the prices of those listings and `comparable_count` is 6
- **VERIFIED BY**: `e2e/tests/e2e/features/ai/magic_listing.feature` `The price comes from similar listings of other sellers`

#### Scenario: Too few similar listings give no price
- **WHEN** a seller asks for a suggestion and 4 prices of similar listings are found
- **THEN** both prices are 0, and with a fifth price a range is returned
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_comparable_prices.py` `test_a_price_needs_five_comparable_listings`

#### Scenario: One extreme price does not move the range
- **WHEN** one of the similar listings costs a thousand times more than the others
- **THEN** the range stays inside the prices of the others
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_comparable_prices.py` `test_one_extreme_price_does_not_move_the_range`

#### Scenario: One seller cannot set the price alone
- **WHEN** 20 similar listings belong to one seller, or all of them to the caller
- **THEN** no price is returned
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_comparable_prices.py` `test_one_seller_cannot_set_the_price`, `contexts/ai/ai/tests/unit/modules/ai_assistant/test_comparable_prices.py` `test_the_listings_of_the_caller_do_not_count`

#### Scenario: A listing that shares one word is not similar
- **WHEN** a seller asks for "Máy ảnh Canon" and the results are vacuum cleaners named "Máy hút bụi"
- **THEN** no price is returned
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_comparable_prices.py` `test_a_listing_that_shares_one_word_does_not_count`

#### Scenario: An outage gives a draft without a price
- **WHEN** the search or the listing read fails or does not answer in time
- **THEN** the title and the description are returned and both prices are 0
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_comparable_prices.py` `test_an_outage_gives_a_draft_without_a_price`
