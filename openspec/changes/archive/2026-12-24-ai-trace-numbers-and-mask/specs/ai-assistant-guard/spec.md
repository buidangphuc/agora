## MODIFIED Requirements

### Requirement: The assistant call is traced with the pinned tags and metadata

THE SYSTEM SHALL trace every unary `ShoppingAssistant` call through `LangfuseLLMTracker` with tag `assistant`, tag
`feature:<id>` and tag `arm:<id>` (the variant key, or `control`), plus `guard_fail` and `guard_error` as decided by the
guard, and metadata `request_id`, `feature`, `arm`, `guard_verdict` and `latency_ms`: the time
from the call to the reply in whole milliseconds, rounded up, without a deferred `flag` check. The metadata SHALL also hold
`token_cost`, rounded to 6 decimals, when `ASSISTANT_INPUT_PRICE_PER_MILLION_TOKENS` and
`ASSISTANT_OUTPUT_PRICE_PER_MILLION_TOKENS` are set, `CHAT_MODEL` answered every model call that wrote a reply and
each of them reported its usage; judge calls are not included. The two prices belong to `CHAT_MODEL`: a reply of a fallback
model or of another model target of the arm has no known cost. An unknown cost SHALL be left out, never sent as 0. The trace SHALL NOT set `scenario:<id>` or
`gold_verdict`; those belong to the runner. The trace input SHALL be the redacted question and the trace output SHALL be
the object `{answer, cards}`: `answer` is the reply after the existing `RedactionPolicy`, and `cards` lists, for each
grounding card the reply was composed from, exactly `listing_id`, `title` (through the same `RedactionPolicy`), `price`,
`currency` and `image_url` (an empty list when no card grounded the reply). The direct export and the deferred export
after a `flag` check SHALL carry the same output. These card facts are listing data and SHALL hold no buyer data (no
principal id, user id or contact data). The judge input of a `hold` or `flag` check SHALL name the listing id, title,
price and currency of each card.

#### Scenario: Every reply carries the assistant tag
- **WHEN** a buyer calls `ShoppingAssistant`
- **THEN** the trace for the returned `request_id` SHALL carry tag `assistant`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_tracing.py` `test_every_reply_is_exported_with_assistant_tag_traced_call`

#### Scenario: The trace carries the arm tag
- **WHEN** a buyer assigned variant `treatment` calls `ShoppingAssistant`
- **THEN** the trace SHALL carry tag `arm:treatment`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_service_records_arm_metadata_and_tag`

#### Scenario: The trace carries feature metadata
- **WHEN** a buyer asks a price question
- **THEN** the trace metadata `feature` SHALL equal `price`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_tracing.py` `test_trace_carries_feature_tag_and_metadata_traced_call`

#### Scenario: A guard failure is recorded in metadata
- **WHEN** the judge fails both a price reply and its regeneration
- **THEN** the trace metadata `guard_verdict` SHALL equal `fail`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_tracing.py` `test_guard_failure_is_recorded_in_tags_and_metadata`

#### Scenario: A guard error is recorded in metadata
- **WHEN** the judge times out on a price reply
- **THEN** the trace metadata `guard_verdict` SHALL equal `error`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_tracing.py` `test_guard_error_is_recorded_in_tags_and_metadata`

#### Scenario: The trace output carries the card facts
- **WHEN** a buyer asks a question grounded by two listings and the reply is exported
- **THEN** the Langfuse trace for the returned `request_id` SHALL have output `answer` equal to the reply and output
  `cards` listing both listings with exactly `listing_id`, `title`, `price`, `currency` and `image_url`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_card_facts.py::test_direct_export_carries_answer_and_card_facts_in_output`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_card_facts.py` `test_direct_export_carries_answer_and_card_facts_in_output`

#### Scenario: The deferred flag export carries the card facts
- **WHEN** a `flag` feature reply is exported after its background check
- **THEN** the exported output SHALL hold the same `answer` and `cards` as a direct export
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_card_facts.py::test_deferred_flag_export_carries_card_facts_in_output`

#### Scenario: Exported card facts hold listing data only
- **WHEN** a buyer with principal id "buyer-1" gets a grounded reply
- **THEN** each exported card SHALL have exactly the keys `listing_id`, `title`, `price`, `currency`, `image_url` and the
  exported output SHALL NOT contain "buyer-1"
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_card_facts.py::test_exported_card_facts_hold_only_listing_fields`

#### Scenario: Card titles pass through the redaction policy
- **WHEN** a grounding card title contains a phone number and an e-mail address
- **THEN** the exported card title SHALL hold `[phone]` and `[email]` instead of them
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_card_facts.py::test_card_title_free_text_is_redacted_in_exported_output`

#### Scenario: A reply without cards exports an empty card list
- **WHEN** no listing grounds the reply
- **THEN** the exported output `cards` SHALL be an empty list and `answer` SHALL be the reply
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_card_facts.py::test_trace_without_cards_exports_an_empty_card_list`

#### Scenario: The judge input names the card facts
- **WHEN** a `hold` feature reply is checked
- **THEN** the judge input SHALL name the listing id, title and price of each grounding card
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_card_facts.py::test_inline_judge_input_holds_the_exported_card_facts`

#### Scenario: A reply carries its measured latency
- **WHEN** a buyer gets a reply whose model call took 1.2341 s, and a `flag` check runs after it
- **THEN** the trace metadata `latency_ms` SHALL be 1235, without the time of the `flag` check
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_figures.py` `test_latency_excludes_the_deferred_guard`

#### Scenario: Reported token usage becomes a cost
- **WHEN** the prices are 100 and 1000 per million tokens and the model reports 200 input and 100 output tokens
- **THEN** the trace metadata `token_cost` SHALL be 0.12
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_figures.py` `test_reported_usage_becomes_a_cost`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_figures.py` `test_a_reply_of_the_first_model_of_the_chain_has_a_cost`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_figures.py` `test_the_configured_prices_belong_to_the_chat_model`

#### Scenario: A rejected model answer still costs
- **WHEN** the model answers with a product that is not in the catalog facts, so the template reply is returned
- **THEN** the trace SHALL carry the cost of that model answer
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_figures.py` `test_a_rejected_model_answer_still_costs`

#### Scenario: A regenerated answer adds its usage
- **WHEN** the judge fails the first reply and the reply is generated again
- **THEN** `token_cost` SHALL be the cost of both model answers
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_figures.py` `test_a_regenerated_answer_adds_its_usage`

#### Scenario: An unknown cost is not exported
- **WHEN** no price is set, or the mock backend answers, or a model call failed or reported no usage, or a fallback
  model or another model target of the arm answered one of the calls
- **THEN** the trace SHALL have no `token_cost`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_figures.py` `test_mock_reply_carries_latency_and_no_cost`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_figures.py` `test_no_price_leaves_no_cost`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_figures.py` `test_a_provider_without_usage_leaves_no_cost`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_figures.py` `test_a_failed_model_call_makes_the_cost_unknown`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_figures.py` `test_another_model_target_has_no_known_price`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_figures.py` `test_a_reply_of_a_fallback_model_has_no_known_price`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_figures.py` `test_one_fallback_answer_makes_the_cost_unknown`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_assistant_trace_figures.py` `test_an_answer_of_an_unnamed_model_has_no_known_price`

#### Scenario: One token price alone stops startup
- **WHEN** only one of the two price settings is set, or a price is 0
- **THEN** loading the settings SHALL fail and name the setting
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/core/test_assistant_settings.py` `test_one_token_price_alone_or_a_zero_price_stops_startup`
