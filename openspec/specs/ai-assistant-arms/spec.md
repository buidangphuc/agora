# ai-assistant-arms Specification

## Purpose
Shopping Assistant A/B arms: a sticky Flipt variant per buyer, and what an arm may vary (prompt version, model target, guard
configuration, retrieval parameters).

## Requirements

### Requirement: The assistant arm comes from a Flipt variant flag and is sticky per buyer

WHEN `RECS_FLIPT_URL` (the existing recommendation Flipt URL, reused) and `ASSISTANT_ARM_FLAG` are set and the forwarded principal has an id, THE SYSTEM SHALL evaluate the
Flipt variant flag with the entity id equal to the lowercase hex HMAC-SHA256 of the principal id under
`LANGFUSE_USER_ID_HMAC_KEY`, so that the same buyer gets the same variant on every call. THE SYSTEM SHALL record
`arm_flag`, `arm` (the variant key, or `control`; also tag `arm:<id>`) and `arm_status` (`assigned`, `none`, `unassigned`) in the trace
metadata. The raw principal id SHALL NOT be sent to Flipt or written to a trace. IF the flag does not exist, the Flipt
call fails, times out after `ASSISTANT_ARM_TIMEOUT_MS` (default 50), or the principal has no id, THEN THE SYSTEM SHALL run
the control arm and set `arm_status` to `none` or `unassigned`. A direct call that forwards no principal at all SHALL be
refused with `UNAUTHENTICATED` before any arm is evaluated, and SHALL export no trace (clarified 2026-12-13).

#### Scenario: The same buyer keeps the same arm
- **WHEN** one buyer calls `ShoppingAssistant` 20 times against a 50/50 flag
- **THEN** all 20 traces SHALL record the same `arm`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_same_buyer_keeps_the_same_arm_sticky_arm`

#### Scenario: Traces never hold the raw principal id
- **WHEN** one buyer calls `ShoppingAssistant` 20 times against a 50/50 flag
- **THEN** none of the 20 traces SHALL contain the raw principal id
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_export_sdk.py` `test_export_trace_reaches_the_installed_langfuse_sdk_with_tags_and_metadata`

#### Scenario: Arms split across buyers
- **WHEN** 400 distinct buyers call `ShoppingAssistant` against a 50/50 flag
- **THEN** each arm SHALL receive between 35% and 65% of the traces
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_arms_split_across_buyers_split`

#### Scenario: Flipt down runs control
- **WHEN** the Flipt endpoint is unavailable
- **THEN** the RPC SHALL answer with status OK
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_flipt_down_service_answers_ok_with_control`; `contexts/ai/ai/tests/unit/bootstrap/test_assistant_wiring.py` `test_llm_backend_wires_guard_arms_and_tracker_into_the_assistant`

#### Scenario: Flipt down records control
- **WHEN** the Flipt endpoint is unavailable
- **THEN** `arm` SHALL be `control`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_flipt_down_service_answers_ok_with_control`; `contexts/ai/ai/tests/unit/transport/test_ai_synthetic_principal.py` `test_rpc_reply_key_joins_the_exported_trace`

#### Scenario: Flipt down marks the arm unassigned
- **WHEN** the Flipt endpoint is unavailable
- **THEN** `arm_status` SHALL be `unassigned`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_flipt_down_service_answers_ok_with_control`

#### Scenario: A direct call without a principal is refused
- **WHEN** `ShoppingAssistant` is called directly over gRPC with no forwarded principal
- **THEN** the RPC SHALL fail with status `UNAUTHENTICATED`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_ai_synthetic_principal.py` `test_missing_principal_is_never_synthetic`

#### Scenario: A direct call without a principal leaves no trace
- **WHEN** `ShoppingAssistant` is called directly over gRPC with no forwarded principal
- **THEN** no trace SHALL be exported for that call
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_ai_synthetic_principal.py` `test_missing_principal_is_never_synthetic`

#### Scenario: A client cannot choose the arm
- **WHEN** a buyer sends a request header `x-arm: treatment`
- **THEN** the recorded `arm` SHALL equal the Flipt result for that buyer
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_client_cannot_choose_the_arm_by_input`

### Requirement: An arm can vary the prompt version, model target, guard config or retrieval parameters

THE SYSTEM SHALL read the variant attachment as JSON with optional keys `prompt_version` (integer, Langfuse prompt
version), `model_target` (a router target string), `guard_config` (same shape as `ASSISTANT_GUARD_CONFIG`, merged over
it per feature) and `retrieval` (`page_size` 1..10, `max_cards` 1..5). A key that is absent SHALL leave the control value.
THE SYSTEM SHALL record the applied keys in the trace metadata as `arm_overrides`. IF the attachment is not valid JSON, a
key is out of range, or a `hold` feature override has an empty `safe_answer`, THEN THE SYSTEM SHALL ignore the whole
attachment, run control values and set `arm_status` to `unassigned`.

#### Scenario: A model target override reaches the model
- **WHEN** the buyer's variant attachment is `{"model_target":"openai:fake-b"}`
- **THEN** the model call SHALL be made with target `openai:fake-b`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_flipt_recorded.py` `test_recorded_flipt_evaluation_response_is_parsed`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_service_with_model_target_arm_reaches_the_llm_end_to_end`; `contexts/ai/ai/tests/unit/modules/test_llm_runtime.py` `test_ainvoke_target_override_calls_only_that_target`

#### Scenario: A model target override is recorded
- **WHEN** the buyer's variant attachment is `{"model_target":"openai:fake-b"}`
- **THEN** `arm_overrides` SHALL list `model_target`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_service_with_model_target_arm_reaches_the_llm_end_to_end`

#### Scenario: A prompt version override selects that prompt
- **WHEN** the variant attachment is `{"prompt_version":3}` and Langfuse is enabled
- **THEN** the system prompt SHALL be fetched with version 3
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_prompt_version_override_is_passed_to_the_llm_call_selects_that_prompt`, `contexts/ai/ai/tests/unit/modules/test_llm_prompt.py` `test_system_prompt_fetches_the_requested_version`

#### Scenario: A prompt version override is recorded
- **WHEN** the variant attachment is `{"prompt_version":3}` and Langfuse is enabled
- **THEN** `arm_overrides` SHALL list `prompt_version`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_prompt_version_override_selects_that_prompt`

#### Scenario: A guard override changes the mode
- **WHEN** the attachment is `{"guard_config":{"price":{"mode":"flag","safe_answer":"x"}}}` and the question is about price
- **THEN** the reply SHALL be returned without waiting for the judge
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_guard_override_changes_the_mode_to_flag`

#### Scenario: A retrieval override bounds the cards
- **WHEN** the attachment is `{"retrieval":{"max_cards":2}}` and the search finds 5 listings
- **THEN** the response SHALL hold exactly 2 `product_cards`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_retrieval_override_bounds_the_cards`

#### Scenario: An out-of-range attachment is ignored
- **WHEN** the attachment is `{"retrieval":{"max_cards":50}}`
- **THEN** the response SHALL follow control values
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_out_of_range_attachment_service_follows_control_and_stays_ok`

#### Scenario: An out-of-range attachment does not fail the RPC
- **WHEN** the attachment is `{"retrieval":{"max_cards":50}}`
- **THEN** the RPC status SHALL be OK
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_out_of_range_attachment_service_follows_control_and_stays_ok`

#### Scenario: An out-of-range attachment is marked unassigned
- **WHEN** the attachment is `{"retrieval":{"max_cards":50}}`
- **THEN** `arm_status` SHALL be `unassigned`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_out_of_range_attachment_service_follows_control_and_stays_ok`

#### Scenario: A control arm sends no overrides
- **WHEN** the variant has no attachment
- **THEN** `arm_overrides` SHALL be empty
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_no_attachment_service_uses_control_values_and_empty_overrides`

#### Scenario: A control arm uses control values
- **WHEN** the variant has no attachment
- **THEN** the control prompt, model, guard config and retrieval SHALL apply
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_no_override_sends_no_target_or_version_to_the_llm_control_values`

### Requirement: A guard override names known features only

A `guard_config` in a variant attachment SHALL hold only the features `price`, `stock`, `returns`, `cod` and `general`. Any other
key SHALL reject the whole attachment, like a value out of range.

#### Scenario: An unknown guard feature is marked unassigned

- **WHEN** the attachment is `{"guard_config":{"return":{"mode":"flag","safe_answer":"x"}}}`
- **THEN** the attachment is rejected, the response follows control values and `arm_status` is `unassigned`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_out_of_range_or_invalid_attachment_is_ignored_whole_unassigned`
