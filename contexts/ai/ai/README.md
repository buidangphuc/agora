# ai

The AI service of the agora platform. It serves the gRPC contract on `GRPC_PORT` (production `50060`) and a small FastAPI surface on `:8000`.

## Scope

- **gRPC** (always on once the app opens its resources): `AIService` (shopping assistant, magic listing, chat copilot, review summary, `ClassifyTags`, `ScreenListing`), `ChatService` (`StreamChat`) and `RecommendationService` (`Recommend`).
- The chat copilot is rules-based by default (`COPILOT_BACKEND=mock`); `llm_router` (needs the `ai` extra) drafts with the LLM within `COPILOT_TIMEOUT_SECONDS` and falls back to the rules when the output is unusable, contradicts the listing facts or promises a delivery time.
- **Assistant limits**: a question holds at most 1000 characters (the gRPC refusal carries the reason `ASSISTANT_MESSAGE_LENGTH`), and only the last 10 earlier turns are kept.
- **HTTP**: `/api/v1/ai/*` (assistant and tag routes), `/healthz`, `/readyz` and `/metrics` (`ai_grpc_requests_total`, which KEDA scales on, the assistant series and `chat_unverified_claim_total`).
- **LLM calls**: every call goes through `LLMInstance.ainvoke(input, *, timeout=None, ...)`, or `LLMInstance.astream` for the chat stream. An `ainvoke` `timeout` is the caller's budget: on expiry the attempted target counts a timeout failure against its breaker, its probe lease is released and `TimeoutError` is raised; an outside cancellation releases the lease without counting. Buyer text, listing titles and tool output are wrapped as delimited data (field cap, delimiter tags stripped, a data rule appended to every system prompt, managed prompts included) in the assistant, judge and copilot prompts.
- **Always on**: Redis, recommendations (Qdrant), the per-principal rate limit (Redis), the chat reply quota (Redis), taxonomy persistence (Redis database `TAXONOMY_REDIS_DATABASE`), gRPC reflection, graceful drain and the request timeout. Settings fail fast without `REDIS_HOST`.
- **Listing screen**: the `ScreenListing` RPC screens a listing for trust enforcement. `SCREEN_BACKEND` selects the backend (`mock` by default, or `llm_router`). The answer names `reasons` of `listing.v1.ModerationReason` and sets `unreadable` when the model answer could not be read.
- **Magic listing**: the category ids and names are those of `listing` (shared test list `contracts/testdata/categories.json`). The chosen category id selects the title, and the draft shows its Vietnamese name; without one, whole words of the title select it. An unknown category stays empty. The price is the 25th to 75th percentile of the prices of similar published listings of other sellers (`comparables.py`): a word search in the category (at most 40 results), a title with at least half of the words, at most 2 listings per seller, at least 5 prices. With fewer, or when `search` or `listing` does not answer within the timeouts of the assistant, both prices are 0 and the seller form says so.
- **Review summary**: `SummarizeReviews` sends the enum `review_sentiment`, unspecified without reviews. The deprecated string `sentiment` stays empty.
- **Tag classification**: `ClassifyTags` (scope `ai.classify`) returns the canonical tags of a listing and of each variant from the taxonomy. Its caller is the `search` indexer: the `listing` service writes a listing event through its outbox, and the indexer classifies that listing and indexes `facet_tags` and nested `skus`. The gateway does not forward the RPC, and no step asks the seller to approve the tags. On HTTP the same classifier answers `POST /api/v1/ai/tags/classify` and `POST /api/v1/ai/tags/classify-sku-hierarchy` (scope `ai.classify`); `/api/v1/ai/tags/explore` and `/api/v1/ai/tags/promote` (scope `admin`) curate the taxonomy. Details: [tag classifier and search filters](../../../docs/architecture/TAG_CLASSIFIER_AND_FILTER_ENRICHMENT.md).
- **Recommendation cache failures**: an unreadable serving pointer keeps the last known generation (retried at most every 5 s); an outage that leaves nothing to serve reports `serving-fallback/serving-fallback/...`. Logs name the kind of the key and the error type, never the key.
- **User erasure**: a Kafka consumer (needs the `kafka` extra and `KAFKA_BROKERS`) on `ERASURE_TOPIC` (default `identity.events`, group `ERASURE_GROUP`) deletes an erased user's chat sessions, quota counters and rate-limit keys from Redis on `UserErased`. A Redis failure retries the same record without committing; undecodable or id-less events park on `ERASURE_DLQ_TOPIC` (default `identity.events.ai.dlq`). Chat quota counters and idempotency keys are keyed by the principal key (`user:<id>`), so the erasure removes them; reservation hashes `QUOTA_REDIS_PREFIX:r:*` are not scanned and expire by their TTL (end of the quota window plus a margin, at most 25 hours by default). Logs carry only a fingerprint of the user id.
- **Three switches**: `CHAT_BACKEND` (`mock` or `llm_router`), `AI_USE_SCOPE_REQUIRED` and `DOCS_ENABLED`. The backends `SCREEN_BACKEND`, `ASSISTANT_BACKEND` and `COPILOT_BACKEND` (each `mock` by default) and the answer guard `ASSISTANT_GUARD_ENABLED` are set separately, see [docs/usage.md](docs/usage.md#switches-and-features). OpenTelemetry starts when `OTEL_EXPORTER_OTLP_ENDPOINT` is set, Langfuse when both Langfuse keys are set.
- API-key Bearer auth for HTTP, gateway-forwarded principal metadata for gRPC, and the app shell: request IDs, error envelope, graceful drain.

Deployment manifests live in `gitops`, not here.

## Project layout

```text
app/
  api/                  Versioned FastAPI routers (ai, health)
  bootstrap/            App factory, platform resources, service composition, gRPC startup
  core/                 Settings, Redis, errors, logging, health, middleware, gRPC metrics
  modules/
    ai/                 llm/ (LangChain + Langfuse), evals/
    business/           ai_assistant/, chat/, listing_screen/, recommendation/, tag_classifier/
    messaging/          kafka/, erasure/
    platform/           identity/, rate_limit/, quota/, model_server/
  transport/grpc/       Servicers, interceptors, error mapping, scopes
docs/                   usage.md, adr/, agents/
evals/                  Eval cases for the eval gate
ops/
  compose/              Docker Compose stacks: local.yaml
  mlops/                MLflow local env example
  observability/        OpenTelemetry collector debug config
scripts/                gen_proto, check_env_example, run_eval, run_history, generate_cases, hash_api_key, seed_flipt_flags, smoke runners
tests/                  Unit and integration tests
```

## Quickstart

```bash
cp .env.example .env
uv sync --frozen --dev --all-extras
make test
make dev
curl http://localhost:8000/healthz
```

`make dev` needs a Redis at `REDIS_HOST` and a Qdrant at `RECS_QDRANT_URL`. The compose stack in `ops/compose/local.yaml` brings up the API and Redis. For Docker, configuration, auth and gRPC, see [docs/usage.md](docs/usage.md).

Placements with `in_stock_only` read live stock from `search` (`SearchService.GetListingStock`) at `RECS_SEARCH_ADDR` (default `localhost:50052`), as the service principal `RECS_SEARCH_PRINCIPAL_ID` (default `service-ai`) with the comma-separated scopes `RECS_SEARCH_PRINCIPAL_SCOPES` (default `search:read`), within `RECS_RETRIEVE_TIMEOUT_MS`. The first `limit` x 2 ranked ids (at most 20, at most 10 per call) are looked up and refilled from the next ranked ids; an absent stock drops only that listing. A failed, rejected or malformed lookup, or a first lookup that runs out of time, returns an empty placement; when the time runs out during a refill, the items confirmed so far are served.

A placement with an `experiment.flag` in `placements.yaml` (`home_feed`: `recs-home-feed-ranker`) asks Flipt at `RECS_FLIPT_URL` (empty = off) for the requester's arm within `RECS_FLIPT_TIMEOUT_MS` (default 50), sending the user or anonymous id only as a SHA-256 hash salted with `RECS_EXPERIMENT_SALT` (required with `RECS_FLIPT_URL` outside dev/local/test). A variant attachment `{"ranking": {"model": "cosine_rank" | "gbdt"}}` overrides the placement's ranker, and other keys are ignored. An attachment that is not a JSON object, or whose `ranking` names no known model, is rejected with the warning `recs_arm.attachment_rejected`: the default ranker serves and the arm is `unassigned`, as on a Flipt failure. `Recommend` returns `model_version` as `<model_version>/<tier>/<ranker>/<arm>` (tier the candidate-ladder strategy that served, `popular` for `global_popular` and the floor, or `serving-fallback`; ranker `similarity`, `fixed_weights` or `gbdt`; arm `none` or `<flag>:<variant>`, `<flag>:unassigned` on a Flipt failure or a rejected attachment), and the served log line carries `tier`, `ranker` and `arm`. `python -m scripts.seed_flipt_flags --url http://localhost:8080` creates the flag disabled with `control` and `similarity` variants and never touches an existing flag.

## Documentation

- [docs/usage.md](docs/usage.md): requirements, quickstart, services and routes, Docker, commands, env defaults, bearer auth.
- [docs/agents/project.md](docs/agents/project.md): feedback loops, checks, and an index of the architecture and AI-engineering docs.
- [docs/adr/](docs/adr/): architecture decision records.
- [../../../openspec/](../../../openspec/): specs and change proposals (repo root).
- [ops/compose/local.yaml](ops/compose/local.yaml): local Docker stack.
