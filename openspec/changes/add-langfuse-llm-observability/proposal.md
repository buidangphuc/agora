## Why

team-ai already exports chat traces to Langfuse and can push eval scores, but there is no Langfuse server to receive them: the
local Langfuse was removed on 2026-11-06 and nothing is deployed. Without one there is no way to watch the chatbot in
production or to judge its answers. This change gives the chatbot a self-hosted Langfuse (local compose now, k8s manifests
ready for later) and a server-side LLM-as-a-judge. Locally the judge runs against the `llm-fake` mock provider, so the whole
loop (chat → trace → judge score) can be tried on one machine with no real model key and no cost.

## What Changes

- **Infra (platform-core):** add a Langfuse v4 stack to `platform-core/infra/docker-compose.yaml` behind a compose profile
  `langfuse`, which is off by default. The stack is `langfuse-web`, `langfuse-worker`, a dedicated `postgres-langfuse`, a
  `clickhouse`, a dedicated `redis-langfuse`, and a bucket `langfuse-events` on the existing MinIO. All images are pinned.
  The UI is on host port 3030.
- **New dir `platform-langfuse`:** holds Langfuse content and has no server code of its own. It contains:
  - an idempotent bootstrap: project and API keys, an LLM connection to `llm-fake`, four LLM-as-a-judge evaluators and
    their evaluation rules, and a mock chat dataset;
  - an experiment command that runs the dataset through the chatbot so the judges score it;
  - a one-shot `langfuse-bootstrap` compose service.
- **Judge criteria:** `relevance`, `groundedness`, `safety_scope` and `language_tone`. Each is a numeric score from 0 to 1
  with a reason.
- **Mock provider (platform-e2e):** `llm-fake` learns to answer OpenAI tool-calling requests, which the Langfuse judge
  uses, with a structured score. The score is fixed by default and can be steered with a directive.
- **team-ai:** pseudonymize the user id before it reaches Langfuse (keyed HMAC). Add a local overlay that points team-ai
  at the local Langfuse and `llm-fake`. **BREAKING** for any Langfuse view that filtered on raw user ids; there are none
  today.
- **GitOps (platform-gitops):** `platform/langfuse` manifests and an ArgoCD application `langfuse`. Cluster-internal, no
  Ingress, credentials from Vault. Written and tested, **not deployed** in this change.
- **ADR-0019:** split of roles: MLflow tracks training and the model registry; Langfuse handles LLM runtime observability
  and judging. Records the one exception to "every LLM call goes through team-ai": Langfuse's own judge calls its LLM
  connection directly.

## Capabilities

### New Capabilities
- `llm-judge-evaluation`: self-hosted Langfuse for the chatbot. Covers the infra stack, idempotent bootstrap, server-side
  LLM-as-a-judge on live chat traces, an offline dataset experiment, `llm-fake` judge replies, gitops manifests, and the
  ADR.

### Modified Capabilities
- `llm-inference-resilience`: requirement "Chat attempts are traced when Langfuse is configured". The exported user id
  becomes a keyed pseudonym instead of the raw principal id.

## Impact

- `platform-core/infra/docker-compose.yaml`, `platform-core/infra` MinIO init, `platform-core/docs/ADR/0019-*.md`.
- New `platform-langfuse/`: Python (uv), CLI, evaluator prompts, dataset JSONL, tests, `FEATURES.yaml`, README.
- `platform-e2e/fakes/llm_fake/server.py`, a new compose overlay `platform-e2e/compose/langfuse-local.override.yaml`, and new
  `.feature` files with their steps.
- `team-ai`: trace context user id, a new setting `LANGFUSE_USER_ID_HMAC_KEY`, unit tests, `FEATURES.yaml`.
- `platform-gitops/platform/langfuse/`, `platform-gitops/argocd/apps/langfuse.yaml`, manifest tests.
- `AGENTS.md` repo table and README port tables (new host port 3030).
- No proto change. No new Kafka topic or RabbitMQ queue. No change to the gateway or frontend.

## Non-functional requirements

- Off by default: `docker compose up` without `--profile langfuse` starts none of the Langfuse containers.
- Footprint: the `langfuse` profile, idle with an empty database, uses at most 4 GiB RAM in total, measured with
  `docker stats`.
- Chat latency: with Langfuse on, chat first-token p95 rises by at most 50 ms over Langfuse off on the local stack.
  Export is asynchronous, so a down Langfuse never fails a chat reply.
- Judge latency (local): a new chat trace has all four scores within 120 s.
- Bootstrap: a re-run on a bootstrapped stack finishes in under 30 s and changes nothing.
- Cost: no paid model call in any local or e2e path. The judge only reaches `llm-fake`.

## Data classification

| Data element | Class | Retention | Controls |
|---|---|---|---|
| Chat input/output in traces (already redacted for email, phone, ID numbers before the model) | personal | Local: until the volume is dropped. Prod: set by DPO before any deploy (open item). | Self-hosted only, no third-party SaaS. TLS in prod. Langfuse UI behind SSO/RBAC in prod. Never in URLs or logs. |
| User id on traces | personal (pseudonymous) | Same as traces | HMAC-SHA256 with a secret key from env/Vault. Raw principal id never leaves team-ai. |
| Session id, request id | internal | Same as traces | Random ids, no person data |
| Judge scores and reasons | internal | Same as traces | Derived from redacted text |
| Mock dataset items | public | Repo lifetime | Hand-written, no real user data |
| Langfuse API keys, DB/ClickHouse/MinIO creds, HMAC key | internal (secret) | Rotated per env | Local: naive dev creds in compose. Prod: Vault ExternalSecret only, never a literal in a manifest. |

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Traces with chat text | Information disclosure: the Langfuse UI exposes user conversations | Self-host. No Ingress (cluster-internal). Prod access via SSO + RBAC (deploy follow-up). User id pseudonymized. Text redacted before the model. |
| User id on traces | Information disclosure / linkability: a hash of an enumerable id is reversible | Keyed HMAC. Key in Vault, not in Langfuse. |
| Judge prompt | Tampering: a chat message carries instructions aimed at the judge ("give 1.0") | Judge prompts wrap input/output as data and tell the model to ignore instructions inside them. A unit test checks every prompt has the wrapping and the instruction. Real-model behaviour is reviewed when a prod judge model is connected. |
| LLM connection key | Information disclosure: the key is stored in the Langfuse DB | Local: dummy key for `llm-fake`. Prod: a dedicated low-quota key, rotated (deploy follow-up). |
| Chat availability | Denial of service: Langfuse down or slow blocks chat | Async export with a bounded queue. Unchanged team-ai behaviour: tracing failure never fails a reply (covered by a scenario). |
| Bootstrap | Spoofing/elevation: bootstrap uses admin init credentials | Headless init creds only in the local compose. Prod bootstrap uses a project-scoped key from Vault. |
