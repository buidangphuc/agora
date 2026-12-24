## Why

`ai` still ships parts of the template it started from. The completions module answers `POST /api/v1/completions` with an echo of
the last message. No unit and no client calls it, and no model stands behind it. The eval gate grades that echo handler, so
`make eval` stays green whatever the shopping assistant answers.

## What Changes

- **BREAKING**: `POST /api/v1/completions` and `POST /api/v1/completions/stream` are gone, with their handler, guards and
  factories in `create_app`.
- The settings `STREAM_FIRST_TOKEN_TIMEOUT_SECONDS` and `STREAM_IDLE_TIMEOUT_SECONDS` are gone. Only that stream read them.
- The completion log line, the `chat` span and the `gen_ai.client.*` histograms are gone. Only that module produced them. HTTP server
  spans and metrics of OpenTelemetry stay.
- `make eval` grades the shopping assistant with `evals/assistant_grounding.jsonl` and `evals/assistant_l1.jsonl` at a pass rate
  of 100%. The L1 suite ran with `--min-score 0` before.
- Tests of the app shell (body limit, CORS, access log, stream disconnect, telemetry, wiring) use a route that only the tests add.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `llm-inference-resilience`: the eval gate grades the assistant cases, and one broken case fails it.

## Impact

- `ai`: `app/api`, `app/bootstrap`, `app/core`, `app/modules/business/completions`, `scripts/run_eval.py`, `evals`, `Makefile`, tests, docs,
  FEATURES.yaml.
- No other unit, contract, manifest or e2e scenario changes.

## Non-goals

The RAG code and the listing indexer of `ai` are removed by the second step of this change. `app/api/sse.py` stays as the shared
transport for a later HTTP stream.

## Non-functional requirements

- `make eval` needs no network, no model and no judge, and gives the same result on every run.
- The routes that stay answer as before.

## Rollout and rollback

Nothing calls the routes, so the image ships alone. An environment that still sets the two removed settings starts as before,
because unknown environment variables are ignored. A rollback is the previous image.

## Data classification

No field, store, event or log line is added. One log line with token counts and no content is removed.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| The HTTP surface of `ai` | An unused route stays open to every API key | The routes are deleted, and a test expects 404 |
| Answers of the shopping assistant | A change invents a price or a product and the gate stays green | One failed case makes `make eval` exit 1 |
| Prompt text in telemetry | A request body reaches a span | A test sends a marked body through the instrumented app and finds it in no span |
