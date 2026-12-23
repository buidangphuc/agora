## ADDED Requirements

### Requirement: The HTTP assistant routes authenticate their caller

`POST /api/v1/ai/assistant`, `/magic-listing` and `/chat-copilot` SHALL require a valid bearer principal and SHALL apply the per-principal rate limit. `/magic-listing` and `/chat-copilot` SHALL also require `listing.write`. `/chat-copilot` SHALL refuse a `seller_id` other than the principal's id with 403 unless the principal holds the `admin` scope, before any listing lookup. A refusal SHALL carry a fixed message and make no LLM call.

#### Scenario: A request without a bearer token is refused
- **WHEN** a client posts to `/api/v1/ai/chat-copilot` without an `Authorization` header
- **THEN** the response is 401 and no listing lookup and no LLM call is made
- **VERIFIED BY**: team-ai tests/integration/test_ai_routes.py test_assistant_routes_require_bearer_token

#### Scenario: A principal without listing.write cannot use the seller tools
- **WHEN** a principal holding only `ai.classify` posts to `/api/v1/ai/magic-listing` and to `/api/v1/ai/chat-copilot`
- **THEN** both responses are 403 and nothing is generated
- **VERIFIED BY**: team-ai tests/integration/test_ai_routes.py test_seller_tools_require_listing_write_scope

#### Scenario: A seller_id that is not the caller's is refused before lookup
- **WHEN** a principal with `listing.write` and id `svc-a` posts to `/api/v1/ai/chat-copilot` with `seller_id` `svc-b`
- **THEN** the response is 403 and no `GetListing` call is made
- **VERIFIED BY**: team-ai tests/integration/test_ai_routes.py test_copilot_other_seller_id_denied_before_lookup

#### Scenario: An admin may act for another seller
- **WHEN** a principal with `listing.write` and `admin` posts to `/api/v1/ai/chat-copilot` with another `seller_id`
- **THEN** the response is 200 with drafts for that seller's listing
- **VERIFIED BY**: team-ai tests/integration/test_ai_routes.py test_copilot_admin_may_use_other_seller_id

#### Scenario: An authorised service gets the same bodies as before
- **WHEN** a principal with `listing.write` posts valid bodies to the three routes
- **THEN** each response is 200 with the unchanged response shape, and a `top_k` of 0 or a title shorter than the minimum is still 422
- **VERIFIED BY**: team-ai tests/integration/test_ai_routes.py test_assistant_returns_no_cards_when_grounding_unavailable

#### Scenario: The per-principal rate limit applies to the HTTP routes
- **WHEN** one principal exceeds the configured per-principal rate on `/api/v1/ai/assistant`
- **THEN** the next call is 429 with a retry-after value
- **VERIFIED BY**: team-ai tests/integration/test_ai_routes.py test_assistant_route_is_rate_limited_per_principal
