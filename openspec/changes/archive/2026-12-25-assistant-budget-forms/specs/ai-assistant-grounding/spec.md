## MODIFIED Requirements

### Requirement: Price ceiling in the message filters the search
The system SHALL parse a maximum price from the buyer message ("dưới 500k", "không quá 1 triệu", "under 300000"), SHALL read a million amount followed by its thousands ("1tr2", "1 triệu 200 nghìn") and a grouped number of thousands ("1.500k") as one amount, SHALL NOT read another number beside the budget as part of it, and SHALL pass it as `max_price` in the search request, and every returned card SHALL have a price at or below it.

#### Scenario: Budget phrase narrows the cards
- **WHEN** a buyer asks "tai nghe dưới 500k" and the catalog holds matching listings priced 300000 and 800000
- **THEN** every returned card has `price` at most 500000
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_adapters.py` `test_search_sends_hybrid_in_stock_budget_and_page_size_five_as_search_read`, `contexts/ai/ai/tests/unit/test_assistant_grounding.py` `test_budget_phrase_is_sent_as_max_price`

#### Scenario: Unit parsing
- **WHEN** the messages "dưới 500k", "không quá 1 triệu", "under 300000" and "tai nghe" are parsed
- **THEN** the parsed ceilings are 500000, 1000000, 300000 and none
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_assistant_grounding.py` `test_max_price_parsing`

#### Scenario: Boundary price is included
- **WHEN** a listing priced exactly 500000 matches "dưới 500k"
- **THEN** the card for that listing is returned
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_assistant_grounding.py` `test_price_equal_to_ceiling_is_kept`

#### Scenario: Unparseable or invalid price phrase sets no ceiling
- **WHEN** a buyer asks "dưới abc" or "dưới 0"
- **THEN** the search request carries no `max_price` and the call does not fail
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_assistant_grounding.py` `test_invalid_price_phrase_sets_no_ceiling`

#### Scenario: Budget of millions and thousands is read whole
- **WHEN** the messages "dưới 1tr2", "không quá 1tr250", "dưới 1 triệu 200 nghìn" and "dưới 1.500k" are parsed
- **THEN** the parsed ceilings are 1200000, 1250000, 1200000 and 1500000
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_assistant_grounding.py` `test_a_budget_of_millions_and_thousands_is_read_whole`

#### Scenario: A number beside the budget is not money
- **WHEN** the messages "giày dưới 1tr size 42", "tivi dưới 10 triệu 4K" and "tai nghe model 1tr2" are parsed
- **THEN** the parsed ceilings are 1000000, 10000000 and none
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_assistant_grounding.py` `test_a_number_beside_the_budget_is_not_read_as_money`
