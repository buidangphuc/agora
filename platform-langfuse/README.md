# platform-langfuse

Content and tooling for the self-hosted Langfuse that observes and judges the chatbot (ADR-0019). The Langfuse stack itself is the compose profile `langfuse` in `platform-core/infra/docker-compose.yaml`; this directory holds only the setup CLI, the judge prompts and the datasets.

MLflow tracks training runs and the model registry; Langfuse handles LLM runtime tracing, prompts and judging.

## Contents

| Path | Purpose |
| --- | --- |
| `langfuse_setup/` | `python -m langfuse_setup bootstrap` and `experiment` |
| `evaluators/*.md` | Judge prompts: `relevance`, `groundedness`, `safety_scope`, `language_tone` (score 0..1 plus a reason) |
| `datasets/chat-mock.jsonl` | 12 hand-written Vietnamese shopping questions with expected-answer criteria |
| `prompts/chat-system.md` | The chat system prompt `team-ai/chat-system` (label `production`); a unit test keeps it equal to team-ai's static prompt |
| `tests/` | Unit tests, no network |

## Quickstart

```bash
docker compose --profile langfuse up -d
docker compose --profile langfuse run --rm langfuse-bootstrap
```

Run team-ai with the Langfuse overlay (`platform-e2e/compose/langfuse-local.override.yaml`), chat as a buyer, then open http://localhost:3030 and sign in with `admin@agora.local` / `agora-langfuse-local`. Each chat trace gets four judge scores within about two minutes. The judge model is the `llm-fake` mock; steer its score with `[[fake judge_score=0.2]]` in a chat message.

Bootstrap is idempotent: it matches objects by name, updates one only when its definition hash differs and never deletes. It exits non-zero naming the failing step (`health-check`, `auth`, `llm-connection`, `evaluators`, `evaluation-rules`, `dataset`, `prompt`) and prints no secret.

Run an experiment over the dataset through the gateway:

```bash
LANGFUSE_BASE_URL=http://localhost:3030 LANGFUSE_PUBLIC_KEY=pk-lf-agora-local LANGFUSE_SECRET_KEY=sk-lf-agora-local \
GATEWAY_URL=http://localhost:8080 \
uv run python -m langfuse_setup experiment --dataset chat-mock --run-name try-1
```

It registers a test buyer, then runs the Langfuse SDK dataset experiment (`dataset.run_experiment`, run name `try-1`). The task streams each item through the gateway with `X-Request-Id: exp-<run>-<item id>`; the experiment item trace carries the tag `chat` (so the evaluation rules judge it) and `request_id` metadata on the task observation. The command waits up to 300 s for the four judge scores and prints `{"run_name": "try-1", "items": N, "means": {"relevance": x, "groundedness": x, "safety_scope": x, "language_tone": x}}`. A run name that already exists (`GET /api/public/experiments?name=&fromStartTime=`; Langfuse 4.88 requires `fromStartTime`) is refused before any message is sent.

## Footprint and verification

- Idle memory of the `langfuse` profile (web, worker, postgres-langfuse, clickhouse, redis-langfuse, minio) after
  bootstrap: about 1.7 GiB, max of 3 `docker stats` samples on 2026-11-27. The budget is 4 GiB.
- Checked live against Langfuse 4.88.0 and `llm-fake` on 2026-11-27: a trace tagged `chat` gets the four judge scores
  (0.8 by default), `[[fake judge_score=0.2]]` gives 0.2 on all four, and with `POST /_mode {"judge":"500"}` the trace gets
  no score.
- `ai/llm_judge.feature` (8 scenarios) passed through the gateway on the feature env `langfuse` on 2026-11-28, together
  with `llm_tracing` and the LLM routing files (33 tests).
- Chat first-token p95 through the gateway, 60 messages after 5 warm-up, team-ai on `llm-fake`, 2026-11-28: Langfuse off
  12.7-14.2 ms, Langfuse on 5.0-7.9 ms with the prompt seeded and 18.9 ms with the prompt deleted (budget: on minus off
  at most 50 ms). Before the fix the prompt fetch retried a 404 on every message and Langfuse on cost 1.6-1.8 s.

## Environment

| Variable | Used by | Meaning |
| --- | --- | --- |
| `LANGFUSE_BASE_URL`, `LANGFUSE_PUBLIC_KEY`, `LANGFUSE_SECRET_KEY` | both | Langfuse project API |
| `LLM_FAKE_BASE_URL` | bootstrap | base URL of the judge's LLM connection (default `http://llm-fake:8099/v1`) |
| `GATEWAY_URL` | experiment | gateway base URL |

## Development

```bash
uv run --extra dev pytest -q
uv run --extra dev ruff check .
```
