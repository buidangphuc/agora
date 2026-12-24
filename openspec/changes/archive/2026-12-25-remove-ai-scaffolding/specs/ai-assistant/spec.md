## REMOVED Requirements

### Requirement: Real-time listing content indexing for AI RAG

**Reason**: the consumer filled a store that no product path read.

**Migration**: none. The assistant finds listings through `search`. The topic `listing.events.dlq` stays, because `engagement` and `notification` park on it.

### Requirement: The local stack runs the assistant grounded by default

**Reason**: it asked for a RAG store in the local stack and a demo catalogue without it. Both are gone.

**Migration**: the requirement "The local stack answers the assistant from search" replaces it.

## ADDED Requirements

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
