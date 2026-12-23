# ai-access-control Specification

## Purpose
Defines the authorization on AI seller tools, review summaries and recommendations, and how the recommendation
subject is bound to the caller.

## Requirements

### Requirement: AI seller tools need seller rights

`MagicListing` and `ChatCopilot` SHALL require `listing.write`. `ChatCopilot` SHALL refuse a `seller_id` other than
the caller's own, unless the caller is an admin. `SummarizeReviews` SHALL require `listing.read`. Errors SHALL name
only the offending fields or carry a fixed message, never internal detail.

#### Scenario: A buyer cannot use the listing generator

- **WHEN** a logged-in buyer calls `MagicListing` through the gateway
- **THEN** the gateway answers HTTP 403
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_ai_servicer.py` `test_magic_listing_missing_scope_is_permission_denied`

#### Scenario: A seller cannot run the copilot as another seller

- **WHEN** a logged-in seller calls `ChatCopilot` through the gateway with another seller's `seller_id`
- **THEN** the gateway answers HTTP 403
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_ai_servicer.py` `test_chat_copilot_rejects_foreign_seller_id`

### Requirement: Recommendations are served for the caller

`Recommend` SHALL serve a signed-in user as themselves, whatever `user_id` the request carries. An anonymous caller
SHALL NOT be able to request recommendations for a `user_id`. An admin or a service MAY request on behalf of a user.

#### Scenario: A buyer cannot fetch another user's recommendations

- **WHEN** a logged-in buyer calls `Recommend` through the gateway with another user's `user_id`
- **THEN** the response is computed for the calling buyer, not for the named user
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_recommendation_servicer.py` `test_user_cannot_impersonate`

### Requirement: The HTTP assistant routes authenticate their caller

`POST /api/v1/ai/assistant`, `/magic-listing` and `/chat-copilot` SHALL require a valid bearer principal and SHALL apply the per-principal rate limit. `/magic-listing` and `/chat-copilot` SHALL also require `listing.write`. `/chat-copilot` SHALL refuse a `seller_id` other than the principal's id with 403 unless the principal holds the `admin` scope, before any listing lookup. A refusal SHALL carry a fixed message and make no LLM call.

#### Scenario: A request without a bearer token is refused
- **WHEN** a client posts to `/api/v1/ai/chat-copilot` without an `Authorization` header
- **THEN** the response is 401 and no listing lookup and no LLM call is made
- **VERIFIED BY**: ai tests/integration/test_ai_routes.py test_assistant_routes_require_bearer_token

#### Scenario: A principal without listing.write cannot use the seller tools
- **WHEN** a principal holding only `ai.classify` posts to `/api/v1/ai/magic-listing` and to `/api/v1/ai/chat-copilot`
- **THEN** both responses are 403 and nothing is generated
- **VERIFIED BY**: ai tests/integration/test_ai_routes.py test_seller_tools_require_listing_write_scope

#### Scenario: A seller_id that is not the caller's is refused before lookup
- **WHEN** a principal with `listing.write` and id `svc-a` posts to `/api/v1/ai/chat-copilot` with `seller_id` `svc-b`
- **THEN** the response is 403 and no `GetListing` call is made
- **VERIFIED BY**: ai tests/integration/test_ai_routes.py test_copilot_other_seller_id_denied_before_lookup

#### Scenario: An admin may act for another seller
- **WHEN** a principal with `listing.write` and `admin` posts to `/api/v1/ai/chat-copilot` with another `seller_id`
- **THEN** the response is 200 with drafts for that seller's listing
- **VERIFIED BY**: ai tests/integration/test_ai_routes.py test_copilot_admin_may_use_other_seller_id

#### Scenario: An authorised service gets the same bodies as before
- **WHEN** a principal with `listing.write` posts valid bodies to the three routes
- **THEN** each response is 200 with the unchanged response shape, and a `top_k` of 0 or a title shorter than the minimum is still 422
- **VERIFIED BY**: ai tests/integration/test_ai_routes.py test_assistant_returns_no_cards_when_grounding_unavailable

#### Scenario: The per-principal rate limit applies to the HTTP routes
- **WHEN** one principal exceeds the configured per-principal rate on `/api/v1/ai/assistant`
- **THEN** the next call is 429 with a retry-after value
- **VERIFIED BY**: ai tests/integration/test_ai_routes.py test_assistant_route_is_rate_limited_per_principal
