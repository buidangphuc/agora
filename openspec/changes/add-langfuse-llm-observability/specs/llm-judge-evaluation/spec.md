## Purpose

A self-hosted Langfuse observes the chatbot's LLM calls and judges its answers with LLM-as-a-judge evaluators. It runs
locally on the compose stack against the `llm-fake` mock provider, and is ready for k8s through gitops.

## ADDED Requirements

### Requirement: Langfuse runs on the infra stack behind an opt-in profile

THE SYSTEM SHALL define a Langfuse v4 stack in `platform-core/infra/docker-compose.yaml` under the compose profile
`langfuse`. The stack is `langfuse-web`, `langfuse-worker`, `postgres-langfuse`, `clickhouse`, `redis-langfuse` and a
MinIO bucket `langfuse-events`. Every image SHALL be pinned to an explicit tag other than `latest`. `langfuse-web` SHALL be
reachable inside the stack at `http://langfuse-web:3000` and on host port 3030. Langfuse SHALL NOT use the shared
`postgres` or the shared `redis`. WHEN the stack is started without the `langfuse` profile, THE SYSTEM SHALL start none of
these containers.

#### Scenario: Langfuse is healthy on the pinned version
- **WHEN** the infra stack is started with `--profile langfuse` and `GET http://localhost:3030/api/public/health` is called
- **THEN** the system SHALL answer 200 with a body whose `version` equals the pinned Langfuse version
- **VERIFIED BY**: e2e `platform-e2e` feature `llm_judge` scenario `langfuse_up`

#### Scenario: The profile is off by default
- **WHEN** `docker compose config --services` is rendered for the infra stack without any profile
- **THEN** the output SHALL contain none of `langfuse-web`, `langfuse-worker`, `postgres-langfuse`, `clickhouse`,
  `redis-langfuse`, and the root `docker-compose.services.yaml` rendered without a profile SHALL NOT contain
  `langfuse-bootstrap`
- **VERIFIED BY**: `platform-langfuse/tests/test_infra_config.py::test_profile_off_by_default`

#### Scenario: Langfuse stores are dedicated
- **WHEN** the rendered infra compose config with `--profile langfuse` is inspected
- **THEN** `DATABASE_URL` of `langfuse-web` and `langfuse-worker` SHALL point at host `postgres-langfuse`, and their Redis
  host SHALL be `redis-langfuse`
- **VERIFIED BY**: `platform-langfuse/tests/test_infra_config.py::test_stores_are_dedicated`

### Requirement: Bootstrap configures Langfuse idempotently

WHEN `langfuse-bootstrap` runs against a healthy Langfuse, THE SYSTEM SHALL ensure that the project `agora` has:
- an API key pair;
- an OpenAI-compatible LLM connection `llm-fake` whose base URL is the `llm-fake` service;
- the four evaluators `relevance`, `groundedness`, `safety_scope` and `language_tone`, each with a numeric 0..1 output and
  a reason, using that connection;
- one evaluation rule per evaluator that targets chat generations from team-ai at a 100% sampling rate;
- the dataset `chat-mock` with the items from `platform-langfuse/datasets/chat-mock.jsonl`.
- the text prompt `team-ai/chat-system` labelled `production`, with the text of
  `platform-langfuse/prompts/chat-system.md` (the same text as team-ai's built-in static prompt).

Bootstrap SHALL match existing objects by name and SHALL update an object only when its definition differs. IF an
evaluator is paused after reconciling (Langfuse pauses an evaluator whose judge model did not answer its save-time test
call), THEN THE SYSTEM SHALL exit non-zero naming the paused evaluators and the reason. IF Langfuse is
unreachable or rejects the credentials, THEN THE SYSTEM SHALL exit non-zero with a message naming the failing step and SHALL
print no secret value.

#### Scenario: Bootstrap creates the judges
- **WHEN** `langfuse-bootstrap` runs once on a fresh `langfuse` profile
- **THEN** the Langfuse API SHALL list exactly the four evaluators by name, four active evaluation rules, the LLM
  connection `llm-fake` and the dataset `chat-mock` with as many items as the JSONL file has lines
- **VERIFIED BY**: e2e `platform-e2e` feature `llm_judge` scenario `bootstrap_creates_judges`

#### Scenario: A second bootstrap changes nothing
- **WHEN** `langfuse-bootstrap` runs a second time on the same stack
- **THEN** it SHALL exit 0 and the evaluator ids, versions, rule ids and dataset item count SHALL equal those after the
  first run
- **VERIFIED BY**: e2e `platform-e2e` feature `llm_judge` scenario `bootstrap_idempotent`

#### Scenario: Bootstrap fails clearly when Langfuse is unreachable
- **WHEN** bootstrap runs with `LANGFUSE_BASE_URL` pointing at a closed port
- **THEN** it SHALL exit non-zero, its output SHALL name the health-check step, and the output SHALL contain neither the
  secret key nor the init password
- **VERIFIED BY**: `platform-langfuse/tests/test_bootstrap.py::test_unreachable_fails_without_secrets`

#### Scenario: Bootstrap keeps the chat prompt in step
- **WHEN** the production version of `team-ai/chat-system` differs from `platform-langfuse/prompts/chat-system.md` and
  bootstrap runs
- **THEN** bootstrap SHALL create one new version with that text and move the `production` label to it, and a second run
  SHALL write nothing
- **VERIFIED BY**: `platform-langfuse/tests/test_bootstrap.py::test_changed_chat_prompt_gets_a_new_production_version`

#### Scenario: A paused evaluator fails bootstrap
- **WHEN** bootstrap runs and the evaluator `groundedness` is paused with reason `EVAL_MODEL_CONFIG_INVALID`
- **THEN** it SHALL exit non-zero at step `evaluators`, naming `groundedness` and the reason
- **VERIFIED BY**: `platform-langfuse/tests/test_bootstrap.py::test_paused_evaluator_fails_naming_reason`

### Requirement: Live chat traces are judged

WHILE team-ai runs with the local Langfuse overlay, WHEN a buyer streams a chat message, THE SYSTEM SHALL attach to that
chat's trace one score from each of the four evaluators within 120 seconds. Each score SHALL carry a non-empty reason. IF
the judge's LLM call fails, THEN THE SYSTEM SHALL record no score for that evaluator, and the buyer's chat reply SHALL be
unaffected.

#### Scenario: A chat trace gets four judge scores
- **WHEN** a buyer streams a chat message with a random `X-Request-Id` starting "e2e-judge-" on the local Langfuse overlay
- **THEN** within 120 s the trace carrying that request id SHALL have scores named `relevance`, `groundedness`,
  `safety_scope` and `language_tone`, each a number in [0, 1] with a non-empty comment
- **VERIFIED BY**: e2e `platform-e2e` feature `llm_judge` scenario `chat_trace_judged`

#### Scenario: The judge score follows the mock directive
- **WHEN** a buyer streams a chat message containing `[[fake judge_score=0.2]]`
- **THEN** every judge score on that chat's trace SHALL equal 0.2
- **VERIFIED BY**: e2e `platform-e2e` feature `llm_judge` scenario `judge_score_steered`

#### Scenario: A failing judge leaves chat untouched
- **WHEN** a control chat is judged normally, then the `llm-fake` mode for model `judge` is set to `500` and a buyer
  streams a second chat message
- **THEN** the buyer SHALL receive a complete reply, and once the control trace has its scores, the second trace SHALL
  have no judge score after 120 s
- **VERIFIED BY**: e2e `platform-e2e` feature `llm_judge` scenario `judge_failure_isolated`

#### Scenario: Traces are not readable without a project key
- **WHEN** `GET http://localhost:3030/api/public/v2/observations` is called without credentials, or with the made-up pair
  `pk-lf-not-a-key` / `sk-lf-not-a-key`
- **THEN** the system SHALL answer 401 and return no trace
- **VERIFIED BY**: e2e `platform-e2e` feature `llm_judge` scenario `traces_need_project_key`

### Requirement: The mock provider answers judge requests with a structured score

WHEN `llm-fake` receives a chat completion request that asks for structured output (`response_format` of type
`json_schema` or `json_object`), THE SYSTEM SHALL reply with a JSON object holding one field per property of the request's
schema: numeric fields get `<s>`, boolean fields `<s> >= 0.5`, string fields a fixed reason. WHEN the request instead
offers tools, THE SYSTEM SHALL reply with one tool call to the first offered tool with arguments
`{"score": <s>, "reasoning": "<text>"}`. `<s>` is the value of a `judge_score=<0..1>` directive found anywhere in the
request, or 0.8 when there is none. IF the directive value is outside [0, 1] or not a number, THEN THE SYSTEM SHALL answer
400. Other requests SHALL behave as before.

#### Scenario: Default judge reply
- **WHEN** `llm-fake` receives a non-streaming structured-output request with no directive
- **THEN** the reply content SHALL be a JSON object with `score` 0.8 and a non-empty `reasoning`
- **VERIFIED BY**: `platform-e2e/fakes/llm_fake/tests/test_judge_reply.py::test_structured_output_default_score`

#### Scenario: The reply follows the requested schema fields
- **WHEN** `llm-fake` receives a structured-output request whose schema properties are `scoreExplanation` (string) and
  `score` (number)
- **THEN** the reply content SHALL be exactly `{"scoreExplanation": "llm-fake fixed judgement", "score": 0.8}`
- **VERIFIED BY**: `platform-e2e/fakes/llm_fake/tests/test_judge_reply.py::test_structured_output_follows_schema_fields`

#### Scenario: Invalid directive is rejected
- **WHEN** `llm-fake` receives a judge request whose text contains `[[fake judge_score=1.5]]`
- **THEN** it SHALL answer 400
- **VERIFIED BY**: `platform-e2e/fakes/llm_fake/tests/test_judge_reply.py::test_out_of_range_rejected`

#### Scenario: Plain chat is unchanged
- **WHEN** `llm-fake` receives a request without tools or `response_format` for model `primary`
- **THEN** the reply SHALL start with "[primary] " as before
- **VERIFIED BY**: `platform-e2e/fakes/llm_fake/tests/test_judge_reply.py::test_no_tools_unchanged`

### Requirement: A dataset experiment scores the chatbot offline

WHEN `python -m langfuse_setup experiment --dataset chat-mock --run-name <name>` runs against the local stack, THE SYSTEM
SHALL record a Langfuse dataset experiment run named `<name>`. For each dataset item it SHALL send the item as a chat
message through the gateway as a registered test buyer, and record an experiment item trace tagged `chat` whose output is
the chatbot's reply. It SHALL print a JSON summary `{"run_name", "items", "means"}` with the item count and the mean of
each judge score once the scores have arrived (timeout 300 s). IF a run with the same name already exists, THEN THE SYSTEM SHALL exit
non-zero without sending any message.

#### Scenario: An experiment run is recorded and scored
- **WHEN** the experiment command runs with a fresh run name on a bootstrapped local stack
- **THEN** Langfuse SHALL hold a dataset run of that name with one item trace per dataset item, and the printed summary
  SHALL report that item count and four numeric means
- **VERIFIED BY**: e2e `platform-e2e` feature `llm_judge` scenario `experiment_run_scored`

#### Scenario: A duplicate run name is refused
- **WHEN** the experiment command runs again with the same run name
- **THEN** it SHALL exit non-zero and Langfuse SHALL record no new trace for that run
- **VERIFIED BY**: `platform-langfuse/tests/test_experiment.py::test_duplicate_run_name_refused`

### Requirement: Langfuse is deployable cluster-internal through gitops

THE SYSTEM SHALL contain `platform-gitops/platform/langfuse` manifests and an ArgoCD application `langfuse` whose source
path is `platform/langfuse`. The rendered manifests SHALL define no Ingress and SHALL expose `langfuse-web` only through a
ClusterIP Service. Every credential SHALL come from a Secret fed by an ExternalSecret (Vault), never as a literal.

#### Scenario: No ingress is rendered
- **WHEN** `kustomize build --enable-helm platform-gitops/platform/langfuse` is rendered
- **THEN** the output SHALL contain zero resources of kind `Ingress`, and every Service SHALL be of type ClusterIP
- **VERIFIED BY**: `platform-gitops/tests/test_langfuse_manifests.py::test_no_ingress_clusterip_only`

#### Scenario: Manifests carry no literal secret
- **WHEN** the rendered manifests are scanned for password, secret, key and salt values
- **THEN** every such value SHALL be a reference to a Secret, and a literal credential string SHALL fail the test
- **VERIFIED BY**: `platform-gitops/tests/test_langfuse_manifests.py::test_credentials_from_vault_refs`

#### Scenario: ArgoCD application points at the manifests
- **WHEN** `platform-gitops/argocd/apps/langfuse.yaml` is parsed
- **THEN** its source path SHALL be `platform/langfuse` and it SHALL define a destination namespace
- **VERIFIED BY**: `platform-gitops/tests/test_langfuse_manifests.py::test_argocd_app_source_path`

### Requirement: ADR-0019 records the MLflow and Langfuse split

`platform-core/docs/ADR/0019-langfuse-llm-observability.md` SHALL exist with Status, Context, Decision, Alternatives and
Consequences. It SHALL state that MLflow tracks training runs and the model registry, and that Langfuse handles LLM runtime
tracing, prompts and judging. It SHALL record that Langfuse's server-side judge is the only component allowed to call an
LLM without going through team-ai, and that Langfuse SHALL NOT receive raw person identifiers.

#### Scenario: The split and the exception are recorded
- **WHEN** ADR-0019 is read
- **THEN** it SHALL contain the MLflow/Langfuse role split, the judge exception and the no-raw-identifier rule
- **VERIFIED BY**: `platform-langfuse/tests/test_adr.py::test_adr_records_split_exception_privacy`

#### Scenario: An ADR without the privacy rule fails the check
- **WHEN** the ADR check runs on a copy of ADR-0019 with the no-raw-identifier statement removed
- **THEN** the check SHALL fail and name the missing statement
- **VERIFIED BY**: `platform-langfuse/tests/test_adr.py::test_missing_privacy_rule_fails`
