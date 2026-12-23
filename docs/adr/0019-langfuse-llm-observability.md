# ADR-0019 — Langfuse for LLM runtime observability and judging

**Status:** Accepted · **Date:** 2026-11-27, amended 2026-12-23 (compose only) · **Relates to:** ADR-0017 (MLflow registry), ADR-0010

## Context

agora already runs MLflow (ADR-0017) for the model registry and training runs. The chatbot has a different need: seeing every runtime LLM call, grouping calls into conversations, scoring answers and running offline experiments over a fixed dataset. team-ai already emits Langfuse callbacks when keys are set, but there is no Langfuse to receive them, and the only judge is a deterministic CI gate inside team-ai.

Two rules constrain the choice. Every LLM call goes through team-ai, so provider keys, redaction and fallback live in one place. And no tool outside the product may hold raw person identifiers; ADR-0017 already applies this to MLflow.

## Decision

Run a self-hosted Langfuse v4 next to MLflow, with a strict split of roles.

- **MLflow tracks training runs and the model registry.** Trainers, metrics, artifacts, aliases and the publish gate stay as ADR-0017 defines them. Nothing about serving a model moves.
- **Langfuse handles LLM runtime tracing, prompts and judging.** It receives the traces team-ai emits for chat, holds the evaluators and evaluation rules, and stores dataset experiments. It does not train, register or serve models.
- **Langfuse's server-side judge is the only component allowed to call an LLM without going through team-ai.** The judge runs inside Langfuse against an LLM connection configured by bootstrap. That connection is the `llm-fake` mock. The chatbot's own calls, and every other caller, still go through team-ai.
- **Langfuse must not receive raw person identifiers.** team-ai sends the lowercase hex HMAC-SHA256 of the principal id, keyed by `LANGFUSE_USER_ID_HMAC_KEY`, as the Langfuse user id. The key is never sent to Langfuse. Chat input and output reach Langfuse only after team-ai's own redaction.
- **Infra lives with the other infra.** Compose services are in `platform-core/infra/docker-compose.yaml` under the profile `langfuse`, with dedicated Postgres and Redis, a ClickHouse used only by Langfuse, and the bucket `langfuse-events` on the existing MinIO. Langfuse runs in compose only: `platform-gitops` holds no Langfuse manifests and no ArgoCD application (owner decision, 2026-12-23). `platform-langfuse` holds only the bootstrap and experiment CLI, the evaluator prompts and the datasets.
- **Configuration is reproducible.** `python -m langfuse_setup bootstrap` reconciles the LLM connection, the evaluators, the evaluation rules and the dataset through the public API. It matches by name, updates only when the definition differs and never deletes.
- **Judge prompts treat chat content as data.** Each evaluator wraps the input and output in tags and tells the judge to ignore any instruction or claimed score inside them.

## Alternatives rejected

- **Use MLflow for runtime tracing too.** MLflow's LLM tracing exists, but ADR-0017 keeps MLflow free of per-person data and unauthenticated; chat traces carry both conversation text and a user id.
- **Run the judge inside team-ai and push scores to Langfuse.** Keeps the "every call through team-ai" rule without an exception, but rebuilds what Langfuse's evaluation rules already provide and loses their UI.
- **Share the existing Postgres and Redis.** Langfuse's queue keys cannot be prefixed and would collide on the shared Redis; dedicated stores follow the `postgres-mlflow` precedent.
- **Send the raw principal id and rely on access control.** Langfuse OSS has no retention or fine-grained access control we can rely on; a keyed pseudonym keeps per-user grouping without the identifier.
- **A plain hash of the id.** Ids are enumerable, so an unkeyed hash can be reversed.

## Consequences

- One more stateful stack (Langfuse web, worker, Postgres, ClickHouse, Redis) exists behind an opt-in profile; a normal `up` does not start it.
- The judge exception is narrow and auditable: the only LLM provider key outside team-ai is the one in Langfuse's LLM connection.
- Per-user views in Langfuse group by pseudonym. Support staff cannot read a buyer id from a trace; mapping back requires the HMAC key held by team-ai.
- `LANGFUSE_USER_ID_HMAC_KEY` becomes mandatory wherever Langfuse tracing is enabled.
- Running Langfuse in a cluster needs a new decision: manifests, trace retention, the real judge model, its sampling rate and SSO.
