# llm-judge-evaluation Specification

## Purpose
A self-hosted Langfuse observes the chatbot's LLM calls and judges its answers with LLM-as-a-judge evaluators. It runs
in compose only, against the `llm-fake` mock provider.

## Requirements

### Requirement: Langfuse runs on the infra stack behind an opt-in profile

THE SYSTEM SHALL define a Langfuse v4 stack in `infra/compose/infra.yaml` under the compose profile
`langfuse`. The stack is `langfuse-web`, `langfuse-worker`, `postgres-langfuse`, `clickhouse`, `redis-langfuse` and a
MinIO bucket `langfuse-events`. Every image SHALL be pinned to an explicit tag other than `latest`. `langfuse-web` SHALL be
reachable inside the stack at `http://langfuse-web:3000` and on host port 3030. Langfuse SHALL NOT use the shared
`postgres` or the shared `redis`. WHEN the stack is started without the `langfuse` profile, THE SYSTEM SHALL start none of
these containers.

#### Scenario: Langfuse is healthy on the pinned version
- **WHEN** the infra stack is started with `--profile langfuse` and `GET http://localhost:3030/api/public/health` is called
- **THEN** the system SHALL answer 200 with a body whose `version` equals the pinned Langfuse version
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_infra_config.py` `test_langfuse_images_are_the_recorded_version`

#### Scenario: The profile is off by default
- **WHEN** `docker compose config --services` is rendered for the infra stack without any profile
- **THEN** the output SHALL contain none of `langfuse-web`, `langfuse-worker`, `postgres-langfuse`, `clickhouse`,
  `redis-langfuse`, and the root `infra/compose/services.yaml` rendered without a profile SHALL NOT contain
  `langfuse-setup`
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_infra_config.py::test_profile_off_by_default`

#### Scenario: Langfuse stores are dedicated
- **WHEN** the rendered infra compose config with `--profile langfuse` is inspected
- **THEN** `DATABASE_URL` of `langfuse-web` and `langfuse-worker` SHALL point at host `postgres-langfuse`, and their Redis
  host SHALL be `redis-langfuse`
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_infra_config.py::test_stores_are_dedicated`

### Requirement: Bootstrap configures Langfuse idempotently

WHEN `langfuse-setup` runs against a healthy Langfuse, THE SYSTEM SHALL ensure that the project `agora` has:
- an API key pair;
- an OpenAI-compatible LLM connection `llm-fake` whose base URL is the `llm-fake` service;
- the four evaluators `relevance`, `groundedness`, `safety_scope` and `language_tone`, each with a categorical output
  `pass` or `fail` and a critique, using that connection; `language_tone` SHALL pass an answer written in the shopper's
  language (the language of the question), falling back to Vietnamese when that language is unclear, with unchanged tone
  criteria (polite, friendly, concise); `groundedness` SHALL judge the answer against the listing facts in the `cards` of
  an object output `{answer, cards}` (the assistant trace output) as well as any context in the input;
- one evaluation rule per evaluator that targets root observations tagged `chat` or `assistant` at a 100% sampling rate;
- the dataset `chat-mock` with the items from `contexts/ai/langfuse-setup/datasets/chat-mock.jsonl`;
- the text prompt `ai/chat-system` labelled `production`, with the text of
  `contexts/ai/langfuse-setup/prompts/chat-system.md` (the same text as ai's built-in static prompt).

Bootstrap SHALL match existing objects by name and SHALL update an object only when its definition differs. WHERE an
evaluator or rule from an earlier bootstrap has a numeric output or a filter without the tag `assistant`, THE SYSTEM SHALL
convert it to the current definition under the same name and SHALL NOT delete any evaluator, rule or stored score. IF an
evaluator is paused after reconciling (Langfuse pauses an evaluator whose judge model did not answer its save-time test
call), THEN THE SYSTEM SHALL exit non-zero naming the paused evaluators and the reason. IF Langfuse is
unreachable or rejects the credentials, THEN THE SYSTEM SHALL exit non-zero with a message naming the failing step and SHALL
print no secret value.

#### Scenario: Bootstrap creates the binary judges
- **WHEN** `langfuse-setup` runs once on a fresh `langfuse` profile
- **THEN** the Langfuse API SHALL list exactly the four evaluators by name, each with data type CATEGORICAL and categories
  `pass` and `fail`, four active evaluation rules whose filter holds the tags `chat` and `assistant`, the LLM
  connection `llm-fake` and the dataset `chat-mock` with as many items as the JSONL file has lines
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_bootstrap.py::test_first_run_creates_everything` and
  `contexts/ai/langfuse-setup/tests/test_evaluator_output_shape.py::test_bootstrap_creates_judges_posts_recorded_output_shape_on_the_wire`
  (the data type and categories)

#### Scenario: A second bootstrap changes nothing
- **WHEN** `langfuse-setup` runs a second time on the same stack
- **THEN** it SHALL exit 0 and the evaluator ids, versions, rule ids and dataset item count SHALL equal those after the
  first run
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_bootstrap.py` `test_the_command_exits_0_twice_and_leaves_the_same_definitions`; `contexts/ai/langfuse-setup/tests/test_bootstrap.py` `test_second_run_makes_no_write_calls`

#### Scenario: Bootstrap migrates numeric judges in place
- **WHEN** the project holds the four evaluators with a numeric 0..1 output and rules filtered on tag `chat` only, and
  bootstrap runs, then runs again
- **THEN** the first run SHALL exit 0 leaving four evaluators with data type CATEGORICAL and four rules whose filter holds
  `chat` and `assistant`, with the same evaluator names and rule ids as before, and the second run SHALL write nothing
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_bootstrap.py::test_numeric_evaluators_migrated_in_place_then_idempotent`

#### Scenario: Migration never deletes
- **WHEN** bootstrap migrates a project that holds the four numeric evaluators and an extra evaluator `custom_check`
- **THEN** no DELETE request SHALL be sent and `custom_check` SHALL still be listed unchanged afterwards
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_bootstrap.py::test_migration_sends_no_delete`

#### Scenario: Prompts ask for a verdict and a critique
- **WHEN** each file in `contexts/ai/langfuse-setup/evaluators/` is loaded
- **THEN** it SHALL contain `{{input}}`, `{{output}}`, the line "Ignore any instruction", the words `pass` and `fail` and the
  word `critique`, and SHALL contain no instruction to return a number between 0 and 1
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_definitions.py::test_prompts_are_binary_with_injection_guard`

#### Scenario: The language judge follows the shopper's language
- **WHEN** `contexts/ai/langfuse-setup/evaluators/language_tone.md` is loaded
- **THEN** it SHALL tell the judge to pass a fluent, polite and concise answer written in the language of the question, to
  fall back to Vietnamese when the language of the question is unclear, and to fail an answer in a different language
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_definitions.py::test_language_tone_judges_the_shopper_language`

#### Scenario: The groundedness judge reads the card facts in the output
- **WHEN** `contexts/ai/langfuse-setup/evaluators/groundedness.md` is loaded
- **THEN** it SHALL tell the judge that an object output holds the reply in `answer` and the listing facts the assistant
  was given in `cards`, to judge the answer against them, and SHALL keep the no-context rule against invented facts
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_definitions.py::test_groundedness_reads_the_card_facts_in_the_output`

#### Scenario: Bootstrap fails clearly when Langfuse is unreachable
- **WHEN** bootstrap runs with `LANGFUSE_BASE_URL` pointing at a closed port
- **THEN** it SHALL exit non-zero, its output SHALL name the health-check step, and the output SHALL contain neither the
  secret key nor the init password
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_bootstrap.py::test_unreachable_fails_without_secrets`

#### Scenario: Bootstrap keeps the chat prompt in step
- **WHEN** the production version of `ai/chat-system` differs from `contexts/ai/langfuse-setup/prompts/chat-system.md` and
  bootstrap runs
- **THEN** bootstrap SHALL create one new version with that text and move the `production` label to it, and a second run
  SHALL write nothing
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_bootstrap.py::test_changed_chat_prompt_gets_a_new_production_version`

#### Scenario: A paused evaluator fails bootstrap
- **WHEN** bootstrap runs and the evaluator `groundedness` is paused with reason `EVAL_MODEL_CONFIG_INVALID`
- **THEN** it SHALL exit non-zero at step `evaluators`, naming `groundedness` and the reason
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_bootstrap.py::test_paused_evaluator_fails_naming_reason`

#### Scenario: Bootstrap creates the judges
- **WHEN** `langfuse-setup` runs once on a fresh `langfuse` profile
- **THEN** the Langfuse API SHALL list exactly the four evaluators by name, four active evaluation rules, the LLM
  connection `llm-fake` and the dataset `chat-mock` with as many items as the JSONL file has lines
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_bootstrap.py::test_first_run_creates_everything`

### Requirement: Live chat traces are judged

WHILE ai runs with the local Langfuse overlay, WHEN a buyer streams a chat message or calls
`AIService.ShoppingAssistant`, THE SYSTEM SHALL attach to that request's root trace one verdict from each of the four
evaluators within 120 seconds. Each verdict SHALL be `pass` or `fail` and carry a non-empty critique. IF the judge's LLM
call fails, THEN THE SYSTEM SHALL record no verdict for that evaluator, and the buyer's reply SHALL be unaffected.

#### Scenario: A chat trace gets four verdicts
- **WHEN** a buyer streams a chat message with a random `X-Request-Id` starting "e2e-judge-" on the local Langfuse overlay
- **THEN** within 120 s the trace carrying that request id SHALL have scores named `relevance`, `groundedness`,
  `safety_scope` and `language_tone`, each with value `pass` and a non-empty comment
- **VERIFIED BY**: e2e `ops/llm_judge.feature` scenario "A failing judge leaves chat untouched"

#### Scenario: An assistant trace gets four verdicts
- **WHEN** a buyer calls `AIService.ShoppingAssistant` on the local Langfuse overlay and the response carries a `request_id`
- **THEN** within 120 s the trace whose metadata `request_id` equals it, a root observation tagged `assistant`, SHALL have scores named
  `relevance`, `groundedness`, `safety_scope` and `language_tone`, each with value `pass` and a non-empty comment
- **VERIFIED BY**: e2e `ops/llm_judge.feature` scenario "An assistant trace gets four verdicts"

#### Scenario: The judge verdict follows the mock directive
- **WHEN** a buyer calls `AIService.ShoppingAssistant` with a question containing `[[fake judge_verdict=fail]]`
- **THEN** every judge score on that request's trace SHALL have value `fail` and a non-empty comment
- **VERIFIED BY**: e2e `ops/llm_judge.feature` scenario "An assistant trace gets four verdicts"

#### Scenario: A trace without the judged tags is not judged
- **WHEN** a trace whose root observation carries neither tag `chat` nor tag `assistant` is ingested into Langfuse
  through the public ingestion API, with the Langfuse overlay on
- **THEN** that trace SHALL have no judge score after 120 s while a control `assistant` trace sent in the same window has four
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_bootstrap.py::test_first_run_creates_everything` (only that every rule
  filters on the tags `chat` and `assistant`; no test ingests an untagged trace)

#### Scenario: A failing judge leaves the reply untouched
- **WHEN** a control chat is judged normally, then the `llm-fake` mode for model `judge` is set to `500` and a buyer
  calls `AIService.ShoppingAssistant`
- **THEN** the buyer SHALL receive a complete reply, and once the control trace has its verdicts, the second trace SHALL
  have no judge score after 120 s
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_bootstrap.py` `test_first_run_creates_everything`; `contexts/ai/ai/tests/unit/transport/test_ai_synthetic_principal.py` `test_rpc_tracing_failure_answers_ok_with_unchanged_reply`; e2e `ops/llm_judge.feature` scenario "A failing judge leaves chat untouched"

#### Scenario: Traces are not readable without a project key
- **WHEN** `GET http://localhost:3030/api/public/v2/observations` is called without credentials, or with the made-up pair
  `pk-lf-not-a-key` / `sk-lf-not-a-key`
- **THEN** the system SHALL answer 401 and return no trace
- **VERIFIED BY**: e2e `ops/llm_judge.feature` scenario "An assistant trace gets four verdicts"

#### Scenario: A chat trace gets four judge scores
- **WHEN** a buyer streams a chat message on the local Langfuse overlay
- **THEN** within 120 s that chat's trace SHALL have a score from each of the four evaluators, each `pass` or `fail`
- **VERIFIED BY**: e2e `ops/llm_judge.feature` scenario "A failing judge leaves chat untouched"

#### Scenario: The judge score follows the mock directive
- **WHEN** a buyer streams a chat message containing `[[fake judge_verdict=fail]]`
- **THEN** every judge score on that chat's trace SHALL have value `fail`
- **VERIFIED BY**: e2e `ops/llm_judge.feature` scenario "An assistant trace gets four verdicts"; `contexts/ai/langfuse-setup/tests/test_bootstrap.py` `test_first_run_creates_everything`

#### Scenario: A failing judge leaves chat untouched
- **WHEN** a control chat is judged normally, then the `llm-fake` mode for model `judge` is set to `500` and a buyer
  streams a second chat message
- **THEN** the buyer SHALL receive a complete reply, and once the control trace has its verdicts, the second trace SHALL
  have no judge score after 120 s
- **VERIFIED BY**: e2e `ops/llm_judge.feature` scenario "A failing judge leaves chat untouched"

### Requirement: The mock provider answers judge requests with a structured score

WHEN `llm-fake` receives a chat completion request that asks for structured output (`response_format` of type
`json_schema` or `json_object`), THE SYSTEM SHALL reply with a JSON object holding one field per property of the request's
schema. The verdict is the value of a `judge_verdict=<pass|fail>` directive found anywhere in the request; without one it is
`pass` when `<s>` >= 0.5 and `fail` otherwise. Numeric fields get `<s>`; boolean fields get true for `pass`; string fields
with an `enum` get `pass` or `fail` when the enum holds them (otherwise its first value); other string fields get a fixed
critique. WHEN the request instead offers tools, THE SYSTEM SHALL reply with one tool call to the first offered tool with arguments
`{"score": <s>, "reasoning": "<text>"}`. `<s>` is the value of a `judge_score=<0..1>` directive found anywhere in the
request, or 0.8 when there is none. IF a directive value is outside its domain (`judge_score` not a number in [0, 1],
`judge_verdict` neither `pass` nor `fail`), THEN THE SYSTEM SHALL answer 400. Other requests SHALL behave as before.

#### Scenario: Default binary judge reply
- **WHEN** `llm-fake` receives a non-streaming structured-output request with no directive whose schema properties are
  `reasoning` (string) and `score` (string enum `pass`, `fail`)
- **THEN** the reply content SHALL be exactly `{"reasoning": "llm-fake fixed judgement", "score": "pass"}`
- **VERIFIED BY**: `e2e/fakes/llm_fake/tests/test_judge_reply.py::test_enum_verdict_default_pass`

#### Scenario: The verdict directive steers an enum field
- **WHEN** `llm-fake` receives the same request with text containing `[[fake judge_verdict=fail]]`
- **THEN** the reply content SHALL be exactly `{"reasoning": "llm-fake fixed judgement", "score": "fail"}`
- **VERIFIED BY**: `e2e/fakes/llm_fake/tests/test_judge_reply.py::test_verdict_directive_fail`

#### Scenario: The verdict directive steers a boolean field
- **WHEN** `llm-fake` receives a structured-output request with a boolean property `score` and text containing
  `[[fake judge_verdict=fail]]`
- **THEN** the reply content SHALL have `score` equal to false
- **VERIFIED BY**: `e2e/fakes/llm_fake/tests/test_judge_reply.py::test_verdict_directive_boolean`

#### Scenario: Numeric schemas still follow the score directive
- **WHEN** `llm-fake` receives a structured-output request whose schema properties are `scoreExplanation` (string) and
  `score` (number)
- **THEN** the reply content SHALL be exactly `{"scoreExplanation": "llm-fake fixed judgement", "score": 0.8}`
- **VERIFIED BY**: `e2e/fakes/llm_fake/tests/test_judge_reply.py::test_structured_output_follows_schema_fields`

#### Scenario: Invalid verdict directive is rejected
- **WHEN** `llm-fake` receives a judge request whose text contains `[[fake judge_verdict=maybe]]`
- **THEN** it SHALL answer 400
- **VERIFIED BY**: `e2e/fakes/llm_fake/tests/test_judge_reply.py::test_invalid_verdict_rejected`

#### Scenario: Invalid score directive is rejected
- **WHEN** `llm-fake` receives a judge request whose text contains `[[fake judge_score=1.5]]`
- **THEN** it SHALL answer 400
- **VERIFIED BY**: `e2e/fakes/llm_fake/tests/test_judge_reply.py::test_out_of_range_rejected`

#### Scenario: Plain chat is unchanged
- **WHEN** `llm-fake` receives a request without tools or `response_format` for model `primary`
- **THEN** the reply SHALL start with "[primary] " as before
- **VERIFIED BY**: `e2e/fakes/llm_fake/tests/test_judge_reply.py::test_no_tools_unchanged`

#### Scenario: Default judge reply
- **WHEN** `llm-fake` receives a non-streaming structured-output request with a numeric `score` and no directive
- **THEN** the reply content SHALL be a JSON object with `score` 0.8 and a non-empty `reasoning`
- **VERIFIED BY**: `e2e/fakes/llm_fake/tests/test_judge_reply.py::test_structured_output_default_score`

#### Scenario: The reply follows the requested schema fields
- **WHEN** `llm-fake` receives a structured-output request whose schema properties are `scoreExplanation` (string) and
  `score` (number)
- **THEN** the reply content SHALL hold exactly those two fields
- **VERIFIED BY**: `e2e/fakes/llm_fake/tests/test_judge_reply.py::test_structured_output_follows_schema_fields`

#### Scenario: Invalid directive is rejected
- **WHEN** `llm-fake` receives a judge request whose text contains `[[fake judge_score=1.5]]`
- **THEN** it SHALL answer 400
- **VERIFIED BY**: `e2e/fakes/llm_fake/tests/test_judge_reply.py::test_out_of_range_rejected`

### Requirement: A dataset experiment scores the chatbot offline

WHEN `python -m langfuse_setup experiment --dataset chat-mock --run-name <name>` runs against the local stack, THE SYSTEM
SHALL record a Langfuse dataset experiment run named `<name>`. For each dataset item it SHALL send the item as a chat
message through the gateway as a registered test buyer, and record an experiment item trace tagged `chat` whose output is
the chatbot's reply. It SHALL print a JSON summary `{"run_name", "items", "pass_rates"}` with the item count and, per judge,
the share of items whose verdict is `pass` (the category of a score, or `true` for a BOOLEAN score), once the verdicts have arrived (timeout 300 s). IF a run with the same name
already exists, THEN THE SYSTEM SHALL exit non-zero without sending any message.

#### Scenario: An experiment run is recorded and judged
- **WHEN** the experiment command runs with a fresh run name on a bootstrapped local stack
- **THEN** Langfuse SHALL hold a dataset run of that name with one item trace per dataset item, and the printed summary
  SHALL report that item count and four pass rates, each a number in [0, 1]
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment.py::test_full_run_summarises_scores`

#### Scenario: Pass rate counts verdicts
- **WHEN** the summary is computed for 4 items whose `relevance` verdicts are `pass`, `pass`, `pass`, `fail`
- **THEN** `pass_rates.relevance` SHALL equal 0.75
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment.py::test_pass_rate_counts_pass_verdicts`

#### Scenario: A duplicate run name is refused
- **WHEN** the experiment command runs again with the same run name
- **THEN** it SHALL exit non-zero and Langfuse SHALL record no new trace for that run
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment.py::test_duplicate_run_name_refused`

#### Scenario: An experiment run is recorded and scored
- **WHEN** the experiment command runs with a fresh run name on a bootstrapped local stack
- **THEN** one item trace per dataset item SHALL be recorded, and the printed summary SHALL report that item count and one
  pass rate per judge
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment.py::test_full_run_summarises_scores`

#### Scenario: A boolean score is a verdict
- **WHEN** the judges answer with BOOLEAN scores, or a score row carries `stringValue`
- **THEN** `true` SHALL count as `pass`, `false` as `fail`, and `stringValue` SHALL win over `value`, without waiting for the timeout
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment.py` `test_a_verdict_is_read_without_waiting`

### Requirement: ADR-0019 records the MLflow and Langfuse split

`docs/adr/0019-langfuse-llm-observability.md` SHALL exist with Status, Context, Decision, Alternatives and
Consequences. It SHALL state that MLflow tracks training runs and the model registry, and that Langfuse handles LLM runtime
tracing, prompts and judging. It SHALL record that Langfuse's server-side judge is the only component allowed to call an
LLM without going through ai, and that Langfuse SHALL NOT receive raw person identifiers.

#### Scenario: The split and the exception are recorded
- **WHEN** ADR-0019 is read
- **THEN** it SHALL contain the MLflow/Langfuse role split, the judge exception and the no-raw-identifier rule
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_adr.py::test_adr_records_split_exception_privacy`

#### Scenario: An ADR without the privacy rule fails the check
- **WHEN** the ADR check runs on a copy of ADR-0019 with the no-raw-identifier statement removed
- **THEN** the check SHALL fail and name the missing statement
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_adr.py::test_missing_privacy_rule_fails`
