## Why

The shopping assistant reads some budgets wrong and searches with the wrong price ceiling:

- "dưới 1 triệu rưỡi" and "dưới 1 triệu 200" are read as 1,000,000 dong, so listings inside the budget are left out.
- "giày size dưới 42" is read as a budget of 42 dong, so no listing is found.

## What Changes

- "rưỡi" after a million amount adds half a million.
- A round number of three digits after a million amount ("1 triệu 200") counts as thousands when it ends the amount: the text ends, or punctuation or a currency follows. A number followed by another word ("1 triệu 200 cái") stays outside the budget, as before.
- A number without a unit is money only from 1,000 dong. Below that it sets no ceiling, and a later budget in the same message is still read.

## Capabilities

### Modified Capabilities
- `ai-assistant-grounding`

## Impact

`contexts/ai/ai` (`ai_assistant/grounding.py`). The check of prices in a model reply uses the same reading of million amounts, so a reply that writes "1 triệu rưỡi" for a card of 1,500,000 dong is accepted. No contract, data, event or configuration change.

## Non-goals

- No size filter: a size stays part of the search text.
- "dưới 500" is not guessed as 500 thousand; it sets no ceiling.
- "1 triệu 200 màu đen" is read as 1,000,000, because the parser cannot tell it from "1 triệu 200 cái".

## Non-functional requirements

- Parsing stays local: no model call and no new dependency.

## Data classification

No new data is collected, stored, logged or sent.

## Threat model

- The message is untrusted text; the result is only an integer or nothing, as before.
- Authorization rules are unchanged.
