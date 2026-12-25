## MODIFIED Requirements

### Requirement: Magic Listing fills the seller form through the gateway

The system SHALL let a seller on `/seller/new`, after entering a title, trigger "AI Tạo Mô Tả"
to fill the description from `ai` (`platform.ai.v1.AIService/MagicListing`) via the gateway, with a suggested category and
a price range when the title or the chosen category gives them.

`category_hint` and `suggested_category_id` SHALL be ids of the categories of `listing`. A chosen category SHALL select the title
template, and the description SHALL show its Vietnamese name and never its id. Without a chosen category, `ai` SHALL infer one
from whole words of the title. An unknown or missing category SHALL give an empty `suggested_category_id` and no category line. A
price SHALL be suggested only for a keyword of the category; otherwise both prices are 0.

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
- **THEN** the category is `cat-electronics`, `cat-beauty` or empty, and the last one has no suggested price
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_magic_listing.py` `test_a_title_is_read_by_whole_words`

#### Scenario: An unknown category stays empty

- **WHEN** the request has a category id that `listing` does not have
- **THEN** `suggested_category_id` is empty and the description has no category line
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_magic_listing.py` `test_an_unknown_category_is_left_out`

#### Scenario: A price of another category is not suggested

- **WHEN** a seller chooses `cat-appliances` for "Áo phủ máy giặt"
- **THEN** both suggested prices are 0
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_magic_listing.py` `test_a_price_of_another_category_is_not_suggested`

#### Scenario: ai and listing have the same categories

- **WHEN** the category table of `listing` and the list of `ai` are compared with `contracts/testdata/categories.json`
- **THEN** all three hold the same ids and names
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/category_contract_pg_test.go` `TestIT_CategoriesAreThoseOfTheSharedList`, `contexts/ai/ai/tests/unit/modules/ai_assistant/test_categories.py` `test_the_categories_are_those_of_the_listing_service`

## ADDED Requirements

### Requirement: Rule-based text reads Vietnamese by whole words

`ai` SHALL fold the letter đ like every other accent when it compares text without accents. The review summary, Magic Listing
and the follow-up questions of the assistant SHALL match whole words. They SHALL compare accents when the text has any, and
ignore them when it was typed without.

#### Scenario: A question with the letter đ reaches its replies

- **WHEN** a buyer asks "Hàng có được đổi trả không shop?" or "Có ưu đãi gì không shop"
- **THEN** the copilot drafts are those for returns and for offers, not the greeting
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_vietnamese_input.py` `test_questions_with_the_letter_d_reach_their_replies`

#### Scenario: A complaint about delivery is not a complaint about the price

- **WHEN** a one-star review says "Giao hàng chậm", with or without accents
- **THEN** the summary names delivery as the only weak point
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_review_aspects.py` `test_a_review_names_only_the_aspects_it_mentions`

#### Scenario: A pink colour is not a broken product

- **WHEN** a review says "Màu hồng xinh"
- **THEN** the summary does not name the product quality
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_review_aspects.py` `test_a_pink_colour_is_not_a_broken_product`

### Requirement: The review summary sends its sentiment as a closed set

`SummarizeReviews` SHALL send the sentiment as the enum `ReviewSentiment` in `review_sentiment`: positive, mixed, neutral or
negative, and unspecified when there are no reviews. The free-text field `sentiment` is deprecated and SHALL stay empty.

#### Scenario: The sentiment is a value of the contract

- **WHEN** a listing has only good reviews, good and bad ones, average ones, bad ones, or none
- **THEN** `review_sentiment` is positive, mixed, neutral, negative or unspecified, and `sentiment` is empty
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_ai_servicer.py` `test_summarize_reviews_sends_the_sentiment_of_the_contract`, `contracts/platform/ai/v1/aidata_compat_test.go` `TestReviewSentimentIsAClosedSet`
