## MODIFIED Requirements

### Requirement: Copilot, Magic Listing and review summary responses carry request_id and model_version
`ChatCopilot`, `MagicListing` and `SummarizeReviews` SHALL set `request_id` to a UUID hex minted per call and `model_version` to the version that produced the output: `rules-v1` for rule output, `rules-v2` for `MagicListing`, whose price comes from comparable listings, and `llm_router:<prompt_version>` for LLM output.

#### Scenario: Copilot response carries provenance
- **WHEN** a seller calls `ChatCopilot` with the mock backend
- **THEN** the response has a 32-character hex `request_id` and `model_version` equal to `rules-v1`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_ai_provenance.py` `test_chat_copilot_has_provenance`

#### Scenario: Copilot LLM output names the prompt version
- **WHEN** `COPILOT_BACKEND=llm_router` and a valid LLM draft set is returned
- **THEN** `model_version` equals `llm_router:` followed by the copilot prompt version
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/business/ai_assistant/test_copilot_backend.py` `test_llm_model_version_names_prompt`

#### Scenario: Magic Listing response carries provenance
- **WHEN** a seller calls `MagicListing` with a title and category
- **THEN** the response has a 32-character hex `request_id` and `model_version` equal to `rules-v2`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_ai_provenance.py` `test_magic_listing_has_provenance`

#### Scenario: Review summary carries provenance
- **WHEN** a buyer calls `SummarizeReviews` with 3 reviews
- **THEN** the response has a 32-character hex `request_id` and `model_version` equal to `rules-v1`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_ai_provenance.py` `test_summarize_reviews_has_provenance`

#### Scenario: Copilot request ids are unique per call
- **WHEN** the same `ChatCopilot` request is sent twice
- **THEN** the two responses carry different `request_id` values
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_ai_provenance.py` `test_request_id_unique_per_call`

#### Scenario: Failed call returns no provenance
- **WHEN** `ChatCopilot` fails with `INVALID_ARGUMENT` because `buyer_message` is empty
- **THEN** the call returns the error status and no response body
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_ai_provenance.py` `test_error_has_no_response_body`
