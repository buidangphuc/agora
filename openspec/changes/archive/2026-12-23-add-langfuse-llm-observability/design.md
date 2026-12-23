## Context

See proposal.md (Why). Current state that shapes the approach:

- **team-ai is already instrumented.**
  - `LangfuseLLMTracker` (`team-ai/app/modules/ai/llm/langfuse.py`) attaches a LangChain `CallbackHandler` per call and
    passes `langfuse_session_id`, `langfuse_user_id` and `request_id` as metadata.
  - Tracing is on exactly when `LANGFUSE_PUBLIC_KEY` and `LANGFUSE_SECRET_KEY` are both set (`app/core/config/ai.py`).
  - The chat path builds `LLMTraceContext(user_id=principal_id, tags=("grpc","chat"))` in
    `app/modules/business/chat/service.py`.
  - team-ai also has an offline eval runner and its own `LlmJudgeEvaluator`. This change does not touch them; see Non-Goals.
- **`llm-fake`** (`platform-e2e/fakes/llm_fake/server.py`) is a stdlib OpenAI-compatible fake.
  - Behaviour is steered by directives (`[[fake primary=429]]`) and `POST /_mode`.
  - It also fakes Langfuse ingestion for the existing `ai/llm_tracing.feature`.
  - It has no tool-calling support today.
- **MLflow is the infra precedent to copy.**
  - Compose: a dedicated `postgres-mlflow` plus a MinIO bucket from `minio-init`, in `platform-core/infra/docker-compose.yaml`.
  - Gitops: `platform-gitops/platform/mlflow` (kustomize, ExternalSecret, no Ingress) plus `argocd/apps/mlflow.yaml`.
  - Tests: `platform-gitops/tests/test_mlflow_manifests.py`.
- **The Langfuse public API supports everything bootstrap needs.**
  - LLM connections: an OpenAI provider with a custom base URL.
  - `/api/public/v2/evaluators` (LLM-as-a-judge definitions, versioned on update) and evaluation rules (filters, sampling,
    evaluator assignment).
  - Datasets.
  - Headless init (`LANGFUSE_INIT_*` env) creates the org, project, keys and admin user on first boot.
  - Langfuse's judge needs a provider that does OpenAI-format **tool calling**.
- **Constraints.** The machine is weak: heavy builds go through `buildlock.sh` one at a time, and only the needed services
  are started. Local first: prod deploy is not part of this change. Images are non-root. No raw ids in logs.

## Goals / Non-Goals

**Goals:**
- One command brings up Langfuse locally. One command bootstraps it. Chatting with the bot then produces traces with four
  judge scores, all against `llm-fake`.
- An offline experiment over a mock dataset reuses the same evaluators.

**Non-Goals:**
- Deploying to staging or prod, and Vault paths and values (deploy follow-up).
- Judging with a real model. Prod LLM connection choice and key are a follow-up.
- Replacing team-ai's own `make eval` gate or `LlmJudgeEvaluator`. They stay as the deterministic CI gate.
- Moving prompts into Langfuse prompt management. The existing `get_prompt` path is untouched.
- Tracing other team-ai surfaces (assistant RAG, magic-listing, chat-copilot) beyond what the existing callback already
  covers. The rules target only chat generations.
- SSO and RBAC for the Langfuse UI (deploy follow-up).

## Decisions

### D1. Infra lives with the other infra; `platform-langfuse` holds content only
The user chose this to follow the MLflow precedent.
- Compose services go in `platform-core/infra/docker-compose.yaml`.
- `platform-langfuse/` holds the bootstrap CLI, evaluator prompts, datasets, the experiment command, tests and
  `FEATURES.yaml`.
- *Alternative rejected:* a self-contained `platform-langfuse` with its own compose and manifests. It splits where infra
  lives and needs a new ArgoCD source root.

### D2. Profile `langfuse`, dedicated stores, existing MinIO
- Langfuse v4 needs Postgres, ClickHouse, Redis and S3.
- `postgres-langfuse` and `redis-langfuse` are dedicated:
  - `postgres-langfuse` follows the `postgres-mlflow` rule of one DB owner;
  - Langfuse's BullMQ keys are `bull:*` and cannot be prefixed, so they would collide on the shared Redis.
- `clickhouse` is new and used only by Langfuse.
- Events and media go to bucket `langfuse-events` on the existing MinIO, created by `minio-init` idempotently.
- Everything sits under the profile `langfuse` so a normal `up` stays light.
- Host port **3030**, because 3000 is team-frontend.
- Container listen ports keep Langfuse defaults.
- *Alternative rejected:* sharing `redis` with a key prefix, which is not supported.

### D3. Judge = Langfuse server-side evaluators (user decision)
- Evaluators are Langfuse LLM-as-a-judge definitions with evaluation rules on live traces, created through the public
  API.
- This is the one sanctioned exception to "every LLM call goes through team-ai". ADR-0019 records it.
- The chatbot's own calls still go through team-ai.
- *Alternative rejected:* run the judge in team-ai and push scores. It keeps the rule but duplicates what Langfuse does
  natively and gives up the evaluation-rule UI.

### D4. Local judge model = `llm-fake` with structured output (user decision)

Found on the live 4.88.0 stack (supersedes the tool-calling assumption below): the judge sends
`response_format: json_schema` and no tools. The save-time test call asks for `{reasoning, score}`, while a live evaluation
asks for `{scoreExplanation, score}`. `llm-fake` therefore fills whatever properties the request's schema lists. Langfuse
also blocks LLM-connection base URLs that resolve to private IPs, so local compose sets
`LANGFUSE_LLM_CONNECTION_WHITELISTED_HOST=llm-fake`. Langfuse pauses an evaluator whose save-time test call fails, so
`llm-fake` must be up when bootstrap runs, and bootstrap fails loudly on a paused evaluator. The tool-calling path stays
in the fake for providers that use it.

- The bootstrap creates an LLM connection `llm-fake`: provider OpenAI, base URL `http://llm-fake:8099/v1`, key `fake`.
  Evaluators use model name `judge` on that connection.
- `llm-fake` answers any request that offers `tools` with a single tool call. The arguments are
  `{"score": s, "reasoning": "llm-fake fixed judgement"}`.
- `s` comes from a `[[fake judge_score=x]]` directive found anywhere in the request, or 0.8 otherwise.
- The directive search covers the whole request, not only the last user message, because the judge prompt embeds the
  chat input.
- The target-mode machinery applies to model `judge` as well. `POST /_mode {"judge":"500"}` makes the judge fail, which
  the isolation scenario needs.
- Builder must verify the exact tool and argument names that the pinned Langfuse version expects (`score` and
  `reasoning` are documented today) and match them.

### D5. Four evaluators, numeric 0..1
`relevance`, `groundedness`, `safety_scope` and `language_tone` each return a number in [0, 1] and a reason.

- **Prompts** live in `platform-langfuse/evaluators/<name>.md`.
- **Injection guard:** prompts wrap `{{input}}` and `{{output}}` in tags and instruct the model to treat them as data. This
  is the same guard as team-ai's `LlmJudgeEvaluator`.
- **Variable mapping:** `input` maps to the generation's input messages (already redacted by team-ai) and `output` to its
  completion.
- **`groundedness` with no retrieved context:** the chat path has no separate retrieval span, so this evaluator judges the
  output against the context present in the input messages. When none is present, its prompt says to score whether the
  answer avoids inventing concrete facts (prices, specs, stock).
- **Rules:** one rule per evaluator, filtered to observations tagged `chat` from service `team-ai`, root generation only,
  sampling 100% locally. The prod sampling rate is a deploy-time setting.
- *Alternative rejected:* booleans for safety. A number keeps one aggregation path, and a threshold can be applied in
  dashboards.

### D6. Pseudonymous user id in team-ai
- team-ai sends `hmac_sha256(LANGFUSE_USER_ID_HMAC_KEY, principal_id).hexdigest()` as the Langfuse user id. Langfuse
  per-user views still group correctly.
- The setting is required when Langfuse is enabled; settings validation fails otherwise. This follows the "no enable
  flags, importing a dependency means using it" rule.
- The key is a dev constant in compose overlays and comes from Vault in prod.
- The existing `ai/llm_tracing.feature` scenario changes from "contains the buyer's id" to "contains the HMAC, not the raw
  id". The e2e step computes the HMAC with the overlay's key.
- *Alternative rejected:* a plain SHA-256. User ids are enumerable, so it can be reversed.

### D7. Bootstrap: headless init and an idempotent reconcile
- First boot uses `LANGFUSE_INIT_ORG_ID`, `LANGFUSE_INIT_PROJECT_ID=agora`, fixed dev public/secret keys and an admin
  user, all in local compose only.
- `langfuse-bootstrap` is a one-shot container built from `platform-langfuse`. It is defined in the root
  `docker-compose.services.yaml` (next to the `platform-finetune` job), in the `langfuse` profile, and depends on
  `langfuse-web` healthy. It runs `python -m langfuse_setup bootstrap`.
- Reconcile model: list → match by name → create if missing → update only if the definition hash differs → never delete.
  The dataset is upserted by item id from the JSONL.
- *Alternative rejected:* clicking through the UI. It cannot be reproduced or tested.

### D8. Experiment through the gateway
- `python -m langfuse_setup experiment --dataset chat-mock --run-name <name>` registers or logs in a test buyer through the
  gateway, the same way platform-e2e support does.
- It uses the Langfuse SDK's dataset experiment API, run name `<run>`. The task for each item streams the item via the
  chat route with `X-Request-Id = exp-<run>-<item>` and returns the reply. The SDK-created item trace is tagged `chat` with
  `metadata.request_id`, so the live evaluation rules judge it.
- team-ai's own chat trace stays separate and is linked only by the request id. Langfuse v4 removed linking an existing
  trace to a dataset run (`dataset-run-items`), because experiments are marked when the trace is created. The user chose
  this option on 2026-11-27 over (a) team-ai setting experiment attributes via a forwarded header, and (b) grouping by
  session only.
- It waits up to 300 s for the scores and prints a JSON summary.
- Going through the gateway respects architecture rule 1 and exercises the real chat path.
- *Alternative rejected:* calling team-ai directly. It bypasses the edge, and team-ai's trace context would differ.

### D9. Gitops: the official Helm chart through kustomize (reversed)
**Reversed on 2026-12-23, owner decision: Langfuse runs in compose only.** The manifests, the ArgoCD application and their
tests are deleted. The text below is the record of what was built.

- `platform/langfuse/kustomization.yaml` uses `helmCharts` with the official `langfuse` chart at a pinned version.
- Values: bundled Postgres, ClickHouse, Redis and S3 off where the cluster already provides them (Postgres/MinIO per
  `infra-shared`), on otherwise. `ingress.enabled=false`. All secrets via `existingSecret` refs fed by `externalsecret.yaml`.
- Plus a bootstrap `Job` and `argocd/apps/langfuse.yaml`.
- Tests render with `kustomize build --enable-helm`.
- *Alternative rejected:* hand-written manifests like MLflow. Langfuse has 6+ components and the chart is the vendor's
  supported path.
- The user confirmed this choice on 2026-11-27.

### D10. e2e runs on an opt-in overlay
`platform-e2e/compose/langfuse-local.override.yaml`:
- layers on `llm-fake.override.yaml`;
- sets team-ai's `LANGFUSE_*` to the local Langfuse (`http://langfuse-web:3000`), the dev keys and the HMAC key.

`llm_judge.feature`:
- is tagged `@langfuse @destructive`;
- applies the overlay itself and restores the standing config in teardown, like `llm_tracing.feature`;
- is not part of the standing suite run, because of the machine budget. It runs with `-m langfuse`.

## Risks / Trade-offs

- **ClickHouse and Langfuse are heavy on a weak machine.** → Profile off by default, a 4 GiB budget check in tasks, start
  only `langfuse` + `team-ai` + `llm-fake` + gateway/identity for the feature.
- **The Langfuse API or tool schema changes between versions.** → Pin the image and SDK. Bootstrap integration is
  verified against the pinned version in e2e. Upgrading is a separate change.
- **120 s judge latency is flaky under load.** → The worker's queue poll interval is lowered in local compose. Steps poll
  rather than sleep. The timeout is a single constant.
- **Prompt injection into the judge.** → Data-tag wrapping and an explicit instruction. Locally `llm-fake` is
  deterministic, so this protects prod only and is reviewed by reading the prompts.
- **Pseudonymization breaks the existing tracing e2e.** → That scenario is updated in this change (MODIFIED requirement).
- **Langfuse OSS self-host may lack automatic data retention.** → Recorded as a DPO and deploy item, not blocking local.

## Data classification / Threat model

See proposal.md. Design refinements:
- The HMAC key is never sent to Langfuse.
- Langfuse init credentials exist only in local compose.

## Migration Plan

1. Merge, then run `docker compose -p platform-core --profile langfuse up -d` and `langfuse-bootstrap`.
2. Run team-ai with the overlay.
3. Rollback is `--profile langfuse down -v`. team-ai without the overlay is unchanged. Turning tracing off means leaving
   both keys empty.
4. Prod deploy is a later change. It needs the Vault paths, the chart values review, the LLM connection key, SSO, the
   retention decision and a sampling rate.

## Builder-check resolutions

These are calls made after the independent review. Each one is the author's call unless marked as the user's.

- **R1. The API exists.** Langfuse docs (checked 2026-11-27) document the public endpoints `/api/public/v2/evaluators`,
  evaluation rules and LLM connections with a custom base URL. They also state that a judge provider must support
  OpenAI-format tool calling. Task 1.1 picks the newest stable version that has all three. If the newest stable lacks
  one, the change stops and returns to the user; there is no internal-endpoint or DB-seeding fallback.
- **R2. Rule target and score placement.**
  - Rules filter traces tagged `chat` and evaluate the **root observation** (`isRootObservation = true`). With a 429 →
    fallback, the root covers the final reply.
  - Scores attach to that trace or to its root observation (Langfuse v4 is observation-centric). Steps accept either.
  - Steps find a trace by listing observations tagged `chat` inside the scenario's time window
    (`/api/public/v2/observations`; v4 has no `GET /api/public/traces`), then matching `metadata.request_id` on the client
    side. They do not rely on a server-side metadata filter.
- **R3. Judge failure needs a positive signal.** `judge_failure_isolated` sends two chats in the same window:
  - one with `[[fake judge_score=0.5]]` while `judge` is `ok`, then sets `judge` to `500` and sends the second;
  - it passes when the control trace gets scores and the failing one has none after the same 120 s;
  - it is serial (`@destructive`), so the global `/_mode` state is safe.
  - Langfuse's own retries are acceptable; the 120 s budget covers them.
- **R4. Two overlays, each with its own job.**
  - `llm-fake-langfuse.override.yaml` stays the fake-ingestion overlay for `ai/llm_tracing.feature` and gains the HMAC key.
  - `langfuse-local.override.yaml` is new and points at the real local Langfuse, for `ai/llm_judge.feature` and manual
    trials.
  - Bootstrap needs `llm-fake` up (see D4). Langfuse test-calls the judge model when an evaluator is saved.
- **R5. The stale team-ai Langfuse compose is deleted.** `team-ai/ops/compose/langfuse.yaml` and `langfuse.env.example`
  are an old standalone stack (port 3000, own stores). Per the rule "stale setup gets deleted, not fixed", this change
  removes them and points `team-ai/.env.example` at port 3030 with the new HMAC key.
- **R6. The HMAC key is mandatory.** No non-local environment sets Langfuse keys today: gitops has none, and
  `.env.example` has them empty. Existing team-ai tests that set both keys (`test_config.py`, `test_application_lifespan.py`)
  are updated to set the HMAC key. `session_id` is a client-chosen opaque id. The spec's "raw principal id SHALL NOT
  appear" is about the principal id only.
- **R7. Measurable budgets.**
  - Footprint: the `langfuse` profile only, idle, after bootstrap, max of 3 `docker stats` samples.
  - p95: 50 sequential chats per run, 3 runs each with Langfuse on and off, compare the median of the run p95s.
- **R8. Prompt injection is not e2e-testable with a deterministic fake.** The threat-model mitigation is enforced by the
  prompt unit test (task 4.1) and by review. Prod judge quality is checked when a real model is connected (Q3).

## Converge findings (2026-11-28, full e2e on env `langfuse`)

- **Trace tags.** team-ai calls the chat model outside a LangChain chain, and for such a root run the Langfuse SDK only
  promotes the `langfuse_tags` metadata key to trace tags; the run's own `tags` stay in metadata. Chat traces therefore had
  no `chat` tag and no rule judged them. team-ai now passes its tags as `langfuse_tags` as well.
- **Prompt fetch latency.** The prompt `team-ai/chat-system` did not exist in Langfuse, so every chat message waited for the
  SDK to retry a 404 (p95 first token 1.6-1.8 s with Langfuse on). User decision: both fixes. Bootstrap seeds the prompt
  from `platform-langfuse/prompts/chat-system.md` (label `production`, a new version only when the text differs), and
  team-ai fetches it with `max_retries=0` and the configured fallback. Measured on vs off p95 is within the 50 ms budget,
  even with the prompt deleted (see `platform-langfuse/README.md`).
- **Experiments API.** `GET /api/public/experiments` in 4.88 requires `fromStartTime`; the run-name check sends the epoch.

## Pinned versions (task 1.1)

- Langfuse server and worker: `4.88.0`. Helm chart `langfuse` `2.3.0` (appVersion 4.83.0, image overridden to 4.88.0).
- ClickHouse `26.10.15-alpine` (25.8 rejects the full-text index syntax in Langfuse 4.88 migrations). Redis `7.4.11-alpine`. Postgres `16-alpine`.
- Endpoints used: `/api/public/health`, `/api/public/llm-connections`, `/api/public/v2/evaluators`,
  `/api/public/v2/evaluation-rules`, datasets and dataset items, `/api/public/v2/observations`, `/api/public/v3/scores`.

## Deploy follow-ups (not in this change)

Void since 2026-12-23 (Langfuse in compose only). They apply again only if a later decision puts Langfuse in a cluster.

- The cluster needs the ClickHouse operator CRDs and cert-manager. The chart 2.x renders with `clickhouse.crdCheck=false`.
- ArgoCD needs `kustomize.buildOptions: --enable-helm` in `argocd-cm`.
- `platform/vault-config` needs a `langfuse` role and the paths `langfuse/{app,project,admin,db,redis,clickhouse,s3}`.
- Build and push the `platform-langfuse` image. `push-images.sh` writes its tag.
- Prod LLM connection key, SSO/RBAC, the retention decision (DPO) and the sampling rate (Q2, Q3).

## Open Questions

- **Q2 (DPO, deploy-time):** retention for trace data in prod, and whether Langfuse OSS's retention support is enough.
- **Q3 (deploy-time):** which real model the prod judge uses and its sampling rate.
