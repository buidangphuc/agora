## ADDED Requirements

### Requirement: The mock reply follows whole phrases of the buyer message

The mock copilot SHALL derive one intent (shipping, stock, price, quality, size or general) from whole words of the buyer
message and SHALL NOT match a phrase inside another word. A word of the buyer
message or of a draft typed without accents SHALL match the unaccented form of a phrase word, and a word typed with accents
SHALL match only the same vowel marks. Digits written against letters SHALL count as separate words. The check that refuses
a stock claim in a draft SHALL match whole phrases in the same way. Both the intent and the claim SHALL match inside one
clause, and any mark, symbol or line break ends a clause.

#### Scenario: A word inside another question does not pick the reply
- **WHEN** a seller calls `ChatCopilot` with "Sản phẩm này có tính năng gì?", "Bên mình có sản phẩm nào khác?" or "Cho mình hỏi giá size L"
- **THEN** the first two get the general drafts and the third the drafts on size, not those on stock or wholesale price
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/business/ai_assistant/test_copilot_intent.py` `test_reply_follows_whole_phrases`

#### Scenario: Words on two sides of a comma are not one phrase
- **WHEN** a seller calls `ChatCopilot` with "Mình muốn mua cho con, không biết màu nào hợp"
- **THEN** the drafts are the general ones, while "hàng authen" gets the drafts on quality
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/business/ai_assistant/test_copilot_intent.py` `test_reply_follows_whole_phrases`

#### Scenario: Naming a product is not a stock claim
- **WHEN** a draft says "Bên mình có sản phẩm nào khác nữa ạ"
- **THEN** it is not treated as a claim that the item is in stock, while "Sản phẩm có sẵn nhé" still is
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/business/ai_assistant/test_copilot_intent.py` `test_availability_claim_needs_whole_phrase`

#### Scenario: A refusal in one clause does not cancel a stock claim in the next
- **WHEN** a draft says "Dạ không, còn hàng bạn nhé ạ" or "Dạ chưa, còn hàng ạ"
- **THEN** it is treated as a claim that the item is in stock, while "Sản phẩm này không còn hàng ạ" is not
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/business/ai_assistant/test_copilot_intent.py` `test_availability_claim_needs_whole_phrase`
