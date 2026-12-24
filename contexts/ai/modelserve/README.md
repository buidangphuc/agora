# modelserve

Internal ML serving router (ADR-0011). A small Python 3.12 / FastAPI service on `:8100` that sits
in front of upstream inference runtimes (Hugging Face Text Embeddings Inference and vLLM). It adds
an HTTP contract adapter, a Redis embedding cache and a global in-flight limit with 429 backpressure.

- **Bounded context:** platform (ML inference plumbing). It owns no business data, no database and no
  proto contract. The only state is the Redis embedding cache.
- **Status:** the router runs in the root `infra/compose/services.yaml` as `modelserve`
  (no host port), with `tei-fake` (a deterministic TEI stand-in, dim 384) as the upstream for embed,
  rerank and generate. ai depends on it for RAG embeddings (`RAG_EMBED_SERVER_URL`). The cluster runs
  it from `infra/gitops/platform/modelserve`, where `tei-embed` (`:8101`) and `tei-rerank` (`:8102`) are
  the same fake. No real TEI or vLLM service is in either.
- **Runtimes are not provisioned here.** Real embeddings, `/rerank` and `/generate` need a TEI embed
  server, a TEI reranker and a vLLM server that you supply yourself.

## 1. Contract

HTTP/JSON only. **There is no authentication or scope check on any endpoint** (see Known gaps).

| Endpoint | Behaviour | Upstream |
|---|---|---|
| `POST /embed` | Body `{"texts": [...]}` or `{"input": str \| [str]}`. Returns `{"embeddings": [[...]]}`. Empty input returns `{"embeddings": []}`. | TEI embed |
| `POST /v1/embeddings` | Same logic, returns OpenAI shape `{"object":"list","data":[{"object":"embedding","index","embedding"}],"model"}`. | TEI embed |
| `POST /rerank` | Body `{"query", "texts", "top_k"?}`, forwarded as is. Not cached. | TEI rerank `/rerank` |
| `POST /generate`, `POST /v1/chat/completions` | Body forwarded unchanged to the same path on vLLM. Upstream status and JSON body are passed through. Not streamed (the response is read with `res.json()`). | vLLM |
| `GET /healthz` | `{"status":"ok"}`. Does not check Redis or upstreams. | none |
| `GET /metrics` | Prometheus text. | none |

Errors: `429` + `Retry-After: 2` when saturated; `503` when an upstream is unreachable; `502` when TEI
returns non-200, an unexpected shape or the wrong vector count (embed/rerank only).

Embed upstream details: cache misses are sent to `{TEI_EMBED_URL}/embed` as `{"inputs": [...]}`. If that
returns non-200, the router retries once at `/v1/embeddings` with `{"input": [...]}`. Accepted upstream
shapes: a bare list, `{"embeddings": ...}`, or OpenAI `{"data": [{"embedding": ...}]}`. The request
`model` field is not sent upstream; it only appears in the `/v1/embeddings` response.

**Known consumers** (both opt-in in their own config; the root compose wires ai, and `e2e/compose/standing.yaml` and the cluster wire `search`):

| Consumer | Setting | Notes |
|---|---|---|
| ai | `RAG_ENABLED=true` with `RAG_EMBED_SERVER_URL=http://modelserve:8100`, `RAG_EMBED_DIM` | Required when RAG is on; the URL has no default. Calls `POST /embed` with `{"texts": [...]}`. Dim default 384 must match the TEI model (`tei-fake` returns 384). |
| `search` | `MODEL_SERVER_URL` (default `http://localhost:8100`), `ENABLE_RERANKER` (default `false`) | Calls `/embed` (1.5 s limit per search) and, if enabled, `/rerank` (2 s HTTP timeout). Embed errors fall back to lexical search. |

`recsys` has no reference to modelserve.

## 2. Events

None. No Kafka producers or consumers.

## 3. Data

No database and no migrations. Redis (`REDIS_URL`) holds the embedding cache:

- Key: `modelserve:embed:{model_version}:{sha256(text)}` (`modelserve/model_version.py`).
- Value: JSON array of floats, written with `SET ... EX EMBED_CACHE_TTL_SECONDS` in a pipeline; reads use `MGET`.
- Bumping `MODEL_VERSION` makes all old entries unreachable (they expire by TTL).
- Redis failures are swallowed and logged (fail-open): the router just treats everything as a miss.

## 4. Configuration

Read by `modelserve/config.py` (pydantic-settings, also loads `.env`). `.env.example` lists all of them;
`tests/test_env_drift.py` fails if the two differ, in either direction.

| Env var | Default | Purpose |
|---|---|---|
| `ROUTER_HOST` | `0.0.0.0` | Bind host |
| `ROUTER_PORT` | `8100` | Bind port |
| `TEI_EMBED_URL` | `http://tei-embed:8101` | Embed upstream |
| `TEI_RERANK_URL` | `http://tei-rerank:8102` | Rerank upstream (not provisioned here) |
| `VLLM_URL` | `http://vllm:8103` | Generate upstream (not provisioned here) |
| `REDIS_URL` | `redis://redis:6379/0` | Cache |
| `EMBED_CACHE_ENABLED` | `true` | Disable to skip Redis entirely |
| `EMBED_CACHE_TTL_SECONDS` | `86400` (1 day) | Cache TTL |
| `EMBED_CACHE_TIMEOUT_SECONDS` | `0.5` | Redis connect and per-operation timeout (`modelserve/cache.py`) |
| `MODEL_VERSION` | `v1` | Cache key namespace |
| `MAX_QUEUE_DEPTH` | `100` | Max concurrent in-flight requests |
| `UPSTREAM_TIMEOUT_SECONDS` | `30.0` | httpx client timeout |

Admission control is one **global** in-flight counter shared by all endpoints, guarded by an asyncio
lock. Rejected requests increment `modelserve_admission_rejections_total{endpoint}`.

Metrics: `modelserve_in_flight_requests{endpoint}`, `modelserve_admission_rejections_total{endpoint}`,
`modelserve_request_duration_seconds{endpoint,status_code}`, `modelserve_cache_hits_total`,
`modelserve_cache_misses_total`. No tracing (no OpenTelemetry code or dependency).

## 5. Run locally

Root stack, from the repo root (router, Redis and the deterministic `tei-fake`; no host port):

```bash
docker compose up -d --build modelserve
```

Standalone, run the router directly:

```bash
make install
make run          # python -m modelserve, http://localhost:8100/docs
```

Direct runs need a reachable Redis and TEI (override `REDIS_URL`, `TEI_EMBED_URL`), or set
`EMBED_CACHE_ENABLED=false` to skip Redis.

Docker image: `Dockerfile` (python:3.12-alpine, `EXPOSE 8100`, `HEALTHCHECK` on `/healthz`, runs
`python -m modelserve`).

## 6. Build, test and lint

| Command | What |
|---|---|
| `make install` | `uv sync --frozen --all-extras` |
| `make lint` | `ruff check .` (line length 110, rules E, F, I, UP, B) |
| `make format` | `ruff format .` |
| `make test` | `pytest -v tests/` |

The gate (`UNITS=modelserve tools/asdlc/ci_local.sh python`, Python 3.12) runs
`make lint` then `make test`. `pyproject.toml` declares `requires-python >=3.10`. Dependencies are
declared in `pyproject.toml` and locked in `uv.lock`; the image installs from the lock.

Tests: `test_admission`, `test_cache`, `test_config`, `test_contract_conformance` (native and OpenAI
shapes), `test_env_drift`, `test_router` (mock upstreams).

## 7. Spec and verification

- `FEATURES.yaml` is in this repo: one entry per scenario of `add-platform-modelserve` (8): 1 `automated`, 7 `not-testable`
  (verified by the unit tests they name). The e2e runs use the router and a deterministic TEI fake from the root `infra/compose/services.yaml` (Redis DB 4); the
  overlay `e2e/compose/standing.yaml` publishes host ports for the tests and points `search` at the router (how to bring it up:
  `e2e/compose/README.md`). The e2e features are `e2e/tests/e2e/features/modelserve/`.
  The unit, contract and router tests above remain the fast check.
- Gates: `make -C e2e features-check` and `make -C e2e spec-check CHANGE=<id>`.
- Changes go through OpenSpec (`openspec/changes/<id>`), per the root README's ASDLC. The original
  change is `openspec/changes/archive/2026-10-10-add-platform-modelserve`. Architecture: ADR-0011.

## 8. Gotchas

- Cache and Redis are fail-open: errors are logged, not returned. The Redis client is created lazily,
  so a wrong `REDIS_URL` does not fail startup.
- Vector dimension is not validated. Changing the TEI model without bumping `MODEL_VERSION` serves
  stale vectors from the cache, and consumers' dims (`RAG_EMBED_DIM`, `search` `EMBEDDING_DIM`)
  must match the model.
- With the default `TEI_RERANK_URL` / `VLLM_URL`, `/rerank` and `/generate` return 503 until those hosts exist; the compose and
  cluster manifests point both at the fake.
- `/healthz` is liveness only; it does not report upstream or Redis health.
- Request latency is recorded for every admitted `/rerank` and `/generate` call, with its status code, but only for
  successful `/embed` calls. A rejected request (429) is counted, not timed.
- The `modelserve_in_flight_requests` gauge is set to the global in-flight count under whichever
  endpoint label last changed it, so per-endpoint values are not meaningful.

## 9. Known gaps

- No authn/authz on any endpoint; it relies on network isolation.
- Runs only against `tei-fake`, in compose and on the cluster. The root compose wires it into ai (RAG embeddings), not into `search`.
- `/rerank` and `/generate` have no real runtime anywhere in the repo, only the fake.
- No streaming for `/generate` or chat completions.
- The rerank and chat paths have unit tests with mock upstreams and no scenario in `e2e/tests/e2e/features/modelserve/`.

## 10. Links

- Root `AGENTS.md` (rules, port table), root `README.md` (ASDLC).
- `docs/adr/0011-model-serving.md`.
- `openspec/changes/archive/2026-10-10-add-platform-modelserve`.
