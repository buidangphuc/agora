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
to fill the description, suggested category, and price range from `ai`
(`platform.ai.v1.AIService/MagicListing`) via the gateway.

#### Scenario: Seller generates a listing description

- **WHEN** a logged-in seller enters a title and clicks the AI generate button on the
  new-listing form
- **THEN** the description and a suggested price range are filled from ai via the gateway
  (not a hardcoded template)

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
