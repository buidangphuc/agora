## REMOVED Requirements

### Requirement: Demo catalog and assistant RAG path are removed

**Reason**: it described the RAG store and `RAG_ENABLED`, which are gone.

**Migration**: the requirement "The assistant reads listings only from search and listing" replaces it.

## ADDED Requirements

### Requirement: The assistant reads listings only from search and listing
The system SHALL NOT serve any built-in demo catalog card. `ai` SHALL hold no listing index and SHALL NOT serve `platform.search.v1.SearchService`: the assistant finds listings through `search` and reads them from `listing`.

#### Scenario: No demo cards when nothing is grounded
- **WHEN** a buyer asks for headphones and no listing is grounded
- **THEN** the response has no product card
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_ai_servicer.py` `test_no_demo_cards_when_nothing_is_grounded`

#### Scenario: ai serves no listing search
- **WHEN** a client lists the gRPC services of ai through reflection
- **THEN** the `platform` services are `AIService`, `ChatService` and `RecommendationService` only
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/core/test_ai_runtime.py` `test_ai_serves_no_listing_search`

#### Scenario: Invalid backend value is rejected at boot
- **WHEN** ai starts with `ASSISTANT_BACKEND=llm_router` and the optional `ai` extra is not installed
- **THEN** startup fails with an error naming `ASSISTANT_BACKEND`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/bootstrap/test_assistant_addon.py` `test_llm_backend_without_the_ai_extra_fails_at_boot`; `contexts/ai/ai/tests/unit/core/test_assistant_settings.py` `test_invalid_backend_value_is_rejected_at_boot`
