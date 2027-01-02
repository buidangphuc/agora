# ai-assistant Specification

## Purpose

The AI assistant capability exposes ai's three AI features to the marketplace
through the standard edge path: the frontend calls the gateway (Connect), the gateway
forwards to ai over gRPC (verifying the JWT once and forwarding `x-principal-*`),
and ai serves `platform.ai.v1.AIService`. The model backend is pluggable
(`CHAT_BACKEND=mock` by default; `llm_router` for a real LLM). The frontend never calls
ai directly.

## Requirements

### Requirement: Shopping Assistant chatbot answers through the gateway

The system SHALL let a buyer ask the AI shopping assistant a question at `/assistant` and
receive a grounded reply, product cards, and suggested follow-ups produced by `ai`
(`platform.ai.v1.AIService/ShoppingAssistant`), routed exclusively through the gateway — never
called directly from the browser.

#### Scenario: Buyer asks the assistant for a recommendation

- **WHEN** a logged-in buyer opens `/assistant` and asks for a product recommendation
- **THEN** the assistant returns a reply referencing catalog products, with product cards and
  follow-up suggestions, sourced from ai via the gateway (not a client-side mock)
- **VERIFIED BY**: `e2e/tests/e2e/features/ai/assistant_grounding.feature` `A published in-stock listing becomes a card`; `apps/buyer/src/features/assistant/AssistantChat.test.tsx` `renders a text-only reply`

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

### Requirement: Chat Copilot suggests seller replies through the gateway

The system SHALL offer a seller, inside a buyer conversation, up to three quick reply
suggestions from `ai` (`platform.ai.v1.AIService/ChatCopilot`), routed through the gateway.

#### Scenario: Seller sees copilot reply suggestions

- **WHEN** a logged-in seller opens a buyer conversation
- **THEN** up to three quick-reply suggestions from ai are shown, retrieved via the gateway
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_ai_servicer.py` `test_chat_copilot_maps_quick_replies`; `apps/buyer/src/lib/gateway/ai.test.ts` `chatCopilot returns quick replies with the response provenance`; `e2e/tests/e2e/features/ai/chat_copilot.feature` `Copilot does not claim stock for an out-of-stock listing`

### Requirement: The local stack answers the assistant from search

The shipped local compose stack SHALL give `ai` the addresses of `search` and `listing`, so that `AIService.ShoppingAssistant` answers
from published listings without any extra overlay. The `ai` container SHALL have no setting of a listing index of its own and SHALL NOT wait for
`modelserve`.

#### Scenario: A published in-stock listing becomes a card

- **WHEN** a seller publishes a listing with a unique title and stock, and a buyer asks the assistant for that title
- **THEN** the response contains a product card whose listing id is that listing's id with its title and price
- **VERIFIED BY**: `e2e/tests/e2e/features/ai/assistant_grounding.feature` `A published in-stock listing becomes a card`

#### Scenario: The ai container needs no listing index

- **WHEN** the `ai` service of the base compose file is read
- **THEN** it has no `RAG_` variable and does not depend on `modelserve`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/core/test_assistant_settings.py` `test_compose_gives_ai_no_listing_index`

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

### Requirement: The assistant bounds what it reads

A question of more than 1000 characters SHALL be refused with a reason, and only the last 10 earlier turns SHALL be kept.

#### Scenario: Assistant limits: A long question is refused

- **WHEN** a question of 1001 characters is sent
- **THEN** it is refused with the limit
- **VERIFIED BY**: `contexts/ai/ai/tests/test_assistant_limits.py` `test_a_long_question_is_refused`

#### Scenario: Assistant limits: Only the last turns are kept

- **WHEN** 15 earlier turns are sent
- **THEN** 10 are kept
- **VERIFIED BY**: `contexts/ai/ai/tests/test_assistant_limits.py` `test_only_the_last_turns_are_kept`
