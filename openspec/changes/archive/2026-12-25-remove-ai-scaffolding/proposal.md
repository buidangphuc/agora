## Why

`ai` still ships parts of the template it started from. The completions module answers `POST /api/v1/completions` with an echo of
the last message. No unit and no client calls it, and no model stands behind it. The eval gate grades that echo handler, so
`make eval` stays green whatever the shopping assistant answers.

`ai` also keeps a second copy of the catalogue. A consumer of `listing.events` embeds every listing into a Qdrant collection, and a
`SearchListings` servicer reads it. The assistant finds listings through `search`, so no product path reads that copy.

## What Changes

- **BREAKING**: `POST /api/v1/completions` and `POST /api/v1/completions/stream` are gone, with their handler, guards and
  factories in `create_app`.
- The settings `STREAM_FIRST_TOKEN_TIMEOUT_SECONDS` and `STREAM_IDLE_TIMEOUT_SECONDS` are gone. Only that stream read them.
- The completion log line, the `chat` span and the `gen_ai.client.*` histograms are gone. Only that module produced them. HTTP server
  spans and metrics of OpenTelemetry stay.
- `make eval` grades the shopping assistant with `evals/assistant_grounding.jsonl` and `evals/assistant_l1.jsonl` at a pass rate
  of 100%. The L1 suite ran with `--min-score 0` before.
- **BREAKING**: `ai` no longer serves `platform.search.v1.SearchService`. `search` serves it, and the contract does not change.
- The RAG module, the listing indexer (group `ai.indexer`), the settings `RAG_*`, `LISTING_INDEXER_*` and `SEARCH_RANKER_VERSION` of
  `ai` and the llama-index packages are gone.
- `ai` no longer calls `modelserve`: compose does not wait for it, `units.yaml` does not declare the call, and the NetworkPolicy of
  `modelserve` no longer admits `ai`.
- Tests of the app shell (body limit, CORS, access log, stream disconnect, telemetry, wiring) use a route that only the tests add.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `llm-inference-resilience`: the eval gate grades the assistant cases, and one broken case fails it.
- `ai-listing-index`: its only requirement is removed, so the archive deletes the capability.
- `ai-assistant`: the indexing requirement is removed, and the local stack answers from `search`.
- `ai-assistant-grounding`: `ai` holds no listing index and serves no listing search.
- `flag-trim`: three switches remain, and the RAG switch is removed.
- `search-attribution`: the requirement for the servicer of `ai` is removed.
- `deploy-runtime`: the standing overlay has no RAG setting.
- `model-serving`: `search` is the only consumer.

## Impact

- `ai`: `app/api`, `app/bootstrap`, `app/core`, `app/modules/business/completions`, `scripts/run_eval.py`, `evals`, `Makefile`, tests, docs,
  FEATURES.yaml.
- `ai` also: `app/modules/ai/rag`, `app/modules/messaging`, `app/transport/grpc/servicers/search.py`, `pyproject.toml`, `uv.lock`.
- `modelserve`: NetworkPolicy, README, FEATURES.yaml. `units.yaml`, `infra/compose/services.yaml`, `e2e/compose`, the GitOps key list, the
  context map and the data architecture page.
- No contract and no e2e scenario changes.

## Non-goals

- Qdrant, the vectors of recommendations and the embeddings of `search` stay.
- The topic `listing.events.dlq` stays, because `engagement` and `notification` park records on it.
- `app/api/sse.py` stays as the shared transport for a later HTTP stream.

## Non-functional requirements

- `make eval` needs no network, no model and no judge, and gives the same result on every run.
- The routes and RPCs that stay answer as before, and the assistant finds the same listings.

## Rollout and rollback

Nothing calls the routes or the servicer, so the image ships alone. An environment that still sets a removed setting starts as before,
because unknown environment variables are ignored. A local Qdrant volume may keep the collection `rag_documents`; nothing reads it, and it
can be deleted. A rollback is the previous image. With `RAG_ENABLED=true` it needs the old NetworkPolicy too.

## Data classification

No field, store, event or log line is added. One derived copy of public listing text (`rag_documents`) is no longer written. One log line with token counts and no content is removed.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| The HTTP surface of `ai` | An unused route stays open to every API key | The routes are deleted, and a test expects 404 |
| Answers of the shopping assistant | A change invents a price or a product and the gate stays green | One failed case makes `make eval` exit 1 |
| Listings that sellers or moderators hid | A second index keeps showing a hidden listing | The index is deleted; `search` is the only one |
| `modelserve`, which has no authentication | A caller that needs no access can reach it | The NetworkPolicy admits only `search`, its indexer and prometheus |
| Prompt text in telemetry | A request body reaches a span | A test sends a marked body through the instrumented app and finds it in no span |
