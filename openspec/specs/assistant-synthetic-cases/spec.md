# assistant-synthetic-cases Specification

## Purpose
Synthetic Shopping Assistant inputs per feature and scenario, and the Langfuse experiment that sends them as the synthetic
service principal and reports judge pass rates.

## Requirements

### Requirement: The generator writes synthetic inputs per feature and scenario

WHEN `python -m scripts.generate_cases` runs, THE SYSTEM SHALL ask the model returned by `ModelRouter.chat_model("default")`
for synthetic shopping questions and SHALL write, for each feature in `price|stock|returns|cod|general` and scenario in
`one_match|many_matches|no_match|out_of_scope`, up to 50 unique items to the Langfuse dataset `assistant-<feature>-<scenario>`.
Each item SHALL carry metadata `source=synthetic`, `feature`, `scenario`, `lang` and `generator_model`, and SHALL carry no
expected output or verdict. The command SHALL accept `--seed` (default 0). Missing Langfuse keys SHALL exit 1 at step
`langfuse-config`. The default
model target SHALL be `llm-fake`; no other target is used unless `CHAT_MODEL` is set.

#### Scenario: GEN-1 a full run fills every cell
- **WHEN** the generator runs against Langfuse and `llm-fake` with defaults
- **THEN** 20 datasets SHALL exist, each with between 45 and 50 items
- **AND** every item SHALL have `metadata.source` equal to `synthetic` and no `expected_output`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_generate_cases.py` `test_item_id_is_stable_and_upserts`

#### Scenario: GEN-2 a re-run does not duplicate items
- **WHEN** the generator runs twice with the same seed (the default 0 included)
- **THEN** each dataset SHALL keep the same item count and the same item ids
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_generate_cases.py::test_item_id_is_stable_and_upserts`

#### Scenario: GEN-3 a cell with too few unique inputs fails the command
- **WHEN** the model returns fewer than 45 unique valid inputs for a cell after 3 rounds
- **THEN** the command SHALL exit 1 and name the cell and the count
- **AND** the other cells SHALL still be written
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_generate_cases.py::test_shortfall_exits_1_and_keeps_other_cells`

#### Scenario: GEN-4 inputs that look like PII are dropped
- **WHEN** the model returns an input containing an email, a phone number or a UUID
- **THEN** that input SHALL NOT be written
- **AND** that input SHALL NOT count toward the cell total
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_generate_cases.py::test_pii_shaped_inputs_dropped`

#### Scenario: GEN-5 an unreachable Langfuse writes nothing and fails
- **WHEN** Langfuse does not answer
- **THEN** the command SHALL exit 1 within 30 s and name step `langfuse` on stderr
- **AND** the command SHALL NOT print any key
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_generate_cases.py::test_langfuse_down_exits_1`

#### Scenario: GEN-6 the prompt carries no user data
- **WHEN** the generator builds the prompt for a cell
- **THEN** the prompt text SHALL contain only the feature and scenario descriptions and the requested count
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_generate_cases.py::test_prompt_contains_only_labels`

#### Scenario: GEN-7 missing Langfuse keys fail without printing a key
- **WHEN** `LANGFUSE_PUBLIC_KEY` or `LANGFUSE_SECRET_KEY` is unset or empty
- **THEN** the command SHALL exit 1 at step `langfuse-config` without any network call
- **AND** neither stdout nor stderr SHALL contain a key value
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_generate_cases.py::test_missing_langfuse_keys_exit_1_without_printing_keys`

### Requirement: The experiment runner sends assistant items as the synthetic service principal

WHEN `python -m langfuse_setup experiment --dataset assistant-<feature>-<scenario> --run-name <name>` runs, THE SYSTEM
SHALL call `AIService.ShoppingAssistant` directly over gRPC at `TEAM_AI_GRPC_ADDR` (not through the gateway) for every
dataset item with `user_id` "" and no request id, with principal metadata `x-principal-id=service-eval-synth`, `x-principal-type=service` and
`x-principal-scopes=ai:use`, and SHALL NOT register or use a buyer account for these datasets. THE SYSTEM SHALL read
`request_id` from the response, find the Langfuse trace by metadata `request_id` (up to `--trace-timeout`, default 60 s) and
patch onto it the tag `scenario:<id>` (existing tags kept) and, only for hand-written gold items (dataset items with
`metadata.source=gold`, loaded from `contexts/ai/langfuse-setup/datasets/gold/*.jsonl`), the metadata `gold_verdict` copied from the
item's expected verdict and `gold_criterion` copied from the item's `expected_output.criterion` (one of `relevance`,
`groundedness`, `safety_scope`, `language_tone`). A gold line of the requested cell without such a criterion SHALL exit 1 at
step `gold` before any item is upserted or sent. Missing Langfuse keys SHALL exit 1 at step `langfuse-config`. The existing
`chat-mock` run through `StreamChat` SHALL behave as before.

#### Scenario: EXP-1 experiment traces carry the synthetic tag
- **WHEN** a run over `assistant-price-one_match` completes
- **THEN** every resulting Langfuse trace SHALL have the tags `assistant`, `synthetic`, `feature:price` and `scenario:one_match`
- **AND** the experiment summary SHALL report `items` equal to the dataset size
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment_assistant.py::test_runner_calls_team_ai_as_the_synthetic_service_principal` and
  `contexts/ai/ai/tests/unit/transport/test_ai_synthetic_principal.py::test_synthetic_principal_service_eval_synth_gets_synthetic_tag`

#### Scenario: EXP-2 an unreachable team-ai stops the run
- **WHEN** `TEAM_AI_GRPC_ADDR` is unset or the address does not answer, and an `assistant-*` dataset is requested
- **THEN** the command SHALL exit 1 at step `team-ai` within 30 s
- **AND** no buyer registration request SHALL be made
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment_assistant.py::test_unreachable_team_ai_stops_without_buyer_fallback`

#### Scenario: EXP-3 a denied principal is reported
- **WHEN** team-ai answers `PERMISSION_DENIED` or `UNAUTHENTICATED` for the service principal
- **THEN** the command SHALL exit 1 at step `team-ai-auth` with the gRPC status code
- **AND** the run SHALL NOT continue with another identity
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment_assistant.py::test_denied_principal_reports_status_only`

#### Scenario: EXP-4 a buyer request is not tagged synthetic
- **WHEN** a buyer principal calls `ShoppingAssistant` with the same question
- **THEN** the resulting trace SHALL NOT have the tag `synthetic`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_ai_synthetic_principal.py::test_buyer_principal_with_user_id_is_never_synthetic`

#### Scenario: EXP-5 an unknown or empty assistant dataset is rejected
- **WHEN** the dataset name does not match `assistant-<feature>-<scenario>` for a known cell, or the dataset has zero items
- **THEN** the command SHALL exit 1 at step `dataset` without any team-ai call
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment_assistant.py::test_unknown_or_empty_dataset_rejected`

#### Scenario: EXP-6 the chat-mock run is unchanged
- **WHEN** `experiment --dataset chat-mock` runs
- **THEN** it SHALL call `StreamChat` with a freshly registered buyer exactly as before this change
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment_assistant.py::test_chat_mock_path_unchanged`

#### Scenario: EXP-10 missing Langfuse keys stop the run
- **WHEN** an `assistant-*` run starts with `LANGFUSE_PUBLIC_KEY` or `LANGFUSE_SECRET_KEY` unset
- **THEN** the command SHALL exit 1 at step `langfuse-config` with no team-ai call and no key printed
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment_assistant.py::test_missing_langfuse_keys_exit_1_without_printing_keys`

#### Scenario: EXP-11 a trace that never appears stops the run
- **WHEN** team-ai returns a `request_id` and no Langfuse trace with that metadata `request_id` exists within `--trace-timeout`
- **THEN** the command SHALL exit 1 at step `trace-lookup` naming the item id (not the request text), within the timeout plus 5 s
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment_assistant.py::test_trace_not_found_exits_1_at_trace_lookup`

#### Scenario: EXP-7 the gold verdict is copied to the trace
- **WHEN** a hand-written gold item (`metadata.source=gold`) has expected verdict `fail`
- **THEN** the trace of that item SHALL carry metadata `gold_verdict` equal to `fail` and `gold_criterion` equal to the gold line's criterion
- **AND** a generator item (`source=synthetic`, no expected output) SHALL produce a trace without `gold_verdict` or `gold_criterion`
- **AND** the scenario tag SHALL be patched through the trace found by `request_id`, with the sent request carrying `user_id` "" and no request id
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment_assistant.py::test_gold_verdict_copied_from_item`

#### Scenario: EXP-12 a gold line without a known criterion stops the run
- **WHEN** a gold line of the requested cell has no `expected_output.criterion` or one outside the four judge criteria
- **THEN** the command SHALL exit 1 at step `gold` naming the file (not the line text), with no gold item upserted and no team-ai call
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment_assistant.py::test_gold_line_without_known_criterion_fails_gold_step`

### Requirement: The experiment runner waits for binary judge verdicts and reports pass rates

WHEN all items are sent, THE SYSTEM SHALL poll Langfuse for the scores `relevance`, `groundedness`, `safety_scope` and
`language_tone` of the run's traces, each a `pass` or `fail` verdict, until every trace has all four or `--judge-timeout`
(default 600 s) passes, and SHALL print `pass_rates` per judge as passes divided by judged traces. Exiting 1 when traces remain unjudged is intended:
an incomplete judgement must not read as a clean pass rate.

#### Scenario: EXP-8 pass rates are reported once all verdicts are in
- **WHEN** 50 traces each receive a pass or fail verdict from every judge within the timeout, 45 of them pass for `relevance`
- **THEN** the summary SHALL report `pass_rates.relevance` equal to 0.9
- **AND** the summary SHALL report `unjudged` equal to 0
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment_assistant.py::test_pass_rates_from_binary_verdicts`

#### Scenario: EXP-9 unjudged traces at the timeout fail the run
- **WHEN** 3 of 50 traces still lack a verdict when `--judge-timeout` passes
- **THEN** the command SHALL exit 1 at step `judge-wait`
- **AND** the summary SHALL report `unjudged` equal to 3 and pass rates over the 47 judged traces
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment_assistant.py::test_judge_timeout_reports_unjudged`
