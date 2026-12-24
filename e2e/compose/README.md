# Compose overlays for e2e

`standing.yaml` holds the settings the whole suite runs with. `tools/devenv/agora_env.py` applies it to
every environment and writes the environment's compose wrapper to `~/.cache/agora-env/<env>/dc.sh`
(`DC_WRAPPER` for the scenarios). `preview.yaml` is for the Kubernetes preview only. Every other file here belongs to one scenario group, or conflicts with a
standing value; add it with an extra `-f` (or `agora_env.py up --overlay <file>`). All of them name services
only (no `container_name`), so they work under any compose project. Without `agora_env.py`, run from the
workspace root so that relative build contexts resolve:

    docker compose -f compose.yaml -f e2e/compose/standing.yaml up -d --build

## `standing.yaml`

| Service | Setting | Why |
|---|---|---|
| `listing`, `order` | `RESERVATION_TTL=20s`, `RESERVATION_SWEEP_INTERVAL=2s` | expired holds are visible in seconds; placed orders are committed and never swept |
| `order` | `PAYMENT_DEADLINE=45s`, `PAYMENT_REMINDER_BEFORE=30s`, `LIFECYCLE_SWEEP_INTERVAL=2s`, `AUTO_COMPLETE_AFTER=12s`, `RETURN_WINDOW=20s`, `RETURN_AUTO_APPROVE_AFTER=30s`, `RETURN_AUTO_REFUND_AFTER=90s`, `SHIP_BY_AFTER=60s` | order lifecycle; the auto-approval stays above the auto-complete time, so a return opened right after shipping is still PENDING then; the automatic refund leaves 90 s for a scenario to answer an approved return, so one that needs it APPROVED for longer uses a cash-on-delivery order |
| `payment` | `PAYOUT_HOLD_WINDOW=20s` | a fresh sale can be paid out (default 7 days) |
| search-indexer | `TOMBSTONE_TTL=30s`, `TOMBSTONE_PURGE_INTERVAL=2s` | the purge scenario; only deleted-listing tombstones are purged |
| `promotion` | `NEW_USER_VERDICT_TIMEOUT=2s`, `NEW_USER_VERDICT_SWEEP_INTERVAL=1s` | new-user vouchers without a referral verdict |
| ai | `RAG_ENABLED=false` | no listing indexer and no Qdrant RAG collection; assistant cards come from `search` |
| ai | `RECS_RETRIEVE_TIMEOUT_MS=200` | a local Docker stack exceeds the 15 ms product default, and Recommend then answers empty |
| ai, `llm-fake` | see "The LLM fake" | the real `llm_router` chat path against a provider that fails on request |
| `search`, search-indexer, `modelserve`, `tei-fake` | see "The embedding fake" | hybrid search and reranking |

Host ports: `llm-fake` 18099, `modelserve` 18100, `tei-fake` 18110, all on 127.0.0.1.

## `preview.yaml`

`agora_env.py preview up` renders this file on the base, without `standing.yaml`. It takes the short timers of
`listing`, `order`, `payment` and `promotion` from `standing.yaml` (`extends`) and turns RAG off. It
leaves out the LLM fake, the embedding fake and every value tuned for them, because the preview chart does not
deploy them: chat answers from the mock backend and `search` keeps the settings of its chart values.

## Scenario overlays

A scenario that needs an overlay carries the tag `@overlay_<name>`, where `<name>.override.yaml` (dashes as
underscores) is the file. That tag is the only place that says so. A run brings the overlays up by itself:

    python tools/devenv/agora_env.py e2e --with-overlays <env> tests/e2e -m "not langfuse"

It runs the untagged scenarios on the stack as it is, then recreates the services the needed overlays name, runs the
tagged scenarios, and recreates those services without the overlays. Overlays on different services are active
together; two overlays on one service get a stage each. Without `--with-overlays` a tagged scenario fails and names
its file.

| Tag | Services | Together with |
|---|---|---|
| `@overlay_account_deletion` | `identity` | every overlay below; not the `@deletion_default` scenarios |
| `@overlay_eval_labeling` | `eval` (`langfuse-worker` when it runs) | every overlay here |
| `@overlay_ga4_fixture` | `analytics` | every overlay here |
| `@overlay_ga4_relay_e2e` | `ga4-relay` | every overlay here |
| `@overlay_ga4_user_id` | `buyer` | every overlay here |
| `@overlay_referral_reward` | `referral`, `order` | every overlay here; not the return-window scenarios, which need the standing 20 s |
| `@overlay_eval_dashboards` | `prometheus` | every overlay here; not the metrics scenarios, because it drops the `ai` scrape job |

`handoff-ttl` and `legal-versions` both set `identity`, like `account-deletion`: `legal-versions` is applied by its own
scenario, and no scenario uses `handoff-ttl` today. `assistant-guard`, `llm-fake-langfuse` and `langfuse-local` all set
`ai`, conflict with each other and are applied by their own scenarios.

`@needs_langfuse` marks the eval scenarios that post traces to the local Langfuse: the same run starts the `langfuse`
profile for them and stops it afterwards. For `@needs_next_dev` it starts the buyer app of the test tree under `next dev` on
a free port, points `BASE_URL` at it and stops it (log: `next-dev.log` in the state directory of the env); the first run
installs the npm workspace. `@needs_git` names a mode the run does not give: the test tree is a git checkout.

| Overlay | Used by | Effect |
|---|---|---|
| `account-deletion.override.yaml` | `identity/account_deletion_erasure.feature`, `identity/account_email_erasure.feature`, `analytics/ga4_relay_claim.feature` (`@overlay_account_deletion`) | `identity` `ACCOUNT_DELETION_CANCEL_WINDOW=20s`, `ACCOUNT_ERASURE_SWEEP_INTERVAL=2s`; the `@deletion_default` scenarios (48 h) need the stack without it |
| `legal-versions.override.yaml` | `identity/legal_consent.feature` stack-level scenarios | `identity` `LEGAL_TERMS_VERSIONS` from `E2E_LEGAL_TERMS_VERSIONS` (default `2026-12,2026-11`, set by the scenario step); applied by the scenario itself (restart of `identity`), restored in teardown (`tests/e2e/step_definitions/legal_consent_steps.py:29`) |
| `llm-fake-langfuse.override.yaml` | `ai/llm_tracing.feature` only | turns Langfuse on in ai, pointed at the fake's ingestion endpoint, with the pseudonym key `LANGFUSE_USER_ID_HMAC_KEY=agora-local-langfuse-hmac` |
| `langfuse-local.override.yaml` | `ai/llm_judge.feature` (`@langfuse @destructive`), manual trials | ai `LANGFUSE_*` pointed at the real local Langfuse `http://langfuse-web:3000` with the dev keys `pk-lf-agora-local` / `sk-lf-agora-local` and `LANGFUSE_USER_ID_HMAC_KEY=agora-local-langfuse-hmac`; needs the `langfuse` profile |
| `eval-labeling.override.yaml` | `eval/*.feature` (`@eval`; `@eval_analytics` needs its Parquet export mount) | publishes `eval` gRPC on `127.0.0.1:${EVAL_HOST_PORT:-50067}` and HTTP on `127.0.0.1:${EVAL_METRICS_HOST_PORT:-18067}`, mounts `${EVAL_ANALYTICS_EXPORT_HOST_DIR:-/tmp/agora-eval-export}` read-only at `/exports/analytics`, and sets short `EVAL_*` worker intervals (`eval` README Known gaps lists the ones the service does not read yet) |
| `assistant-guard.override.yaml` | `ai/assistant_guard.feature`, `ai/assistant_arms.feature`, `ai/assistant_metrics.feature` (change eval-inline-guard) | ai `ASSISTANT_BACKEND=llm_router`, `JUDGE_CHAT_MODEL=openai:guard-judge`, `ASSISTANT_GUARD_*` from `E2E_GUARD_*`, Langfuse keys pointed at `E2E_LANGFUSE_URL` (default the llm-fake ingestion endpoint); applied by the scenarios themselves (`tests/e2e/support/assistant_guard_support.py:388`), restored when the test process exits |
| `eval-dashboards.override.yaml` | `ops/eval_dashboards.feature` | Prometheus scrapes a fixture target on the host (`EVAL_FIXTURE_PORT`, default 18123); needs the `observability` services |
| `ga4-fixture.override.yaml` | `test_ga4_export_import.py` | `analytics` `MOCK_DATA=ga4export` with the fixture dataset |
| `ga4-user-id.override.yaml` | `tracking/ga4_destination.feature` (`@overlay_ga4_user_id`) | `buyer` `GA4_USER_ID_HMAC_KEY` from `E2E_GA4_USER_ID_HMAC_KEY`, a throwaway value that `--with-overlays` generates per run and also gives to the test |
| `ga4-relay-e2e.override.yaml` | `test_ga4_purchase_relay.py`, `test_ga4_relay_claim.py` | gives `ga4-relay` a secret and an endpoint on the host mock (`GA4_MOCK_PORT`, default 18120) and publishes 50059 |
| `handoff-ttl.override.yaml` | the hand-off TTL scenario | `identity` `ENV=test`, `HANDOFF_TTL_OVERRIDE=5s`; the other hand-off scenarios need the 60 s default |
| `referral-reward.override.yaml` | `referral/referral_reward.feature` | `referral` 1 s sweep and a daily cap of 2, `order` `RETURN_WINDOW=3s` (replaces the standing 20 s) |

## The LLM fake (change ai-path-resilience)

`e2e/fakes/llm_fake/` is a stdlib-only, OpenAI-compatible fake provider that can be
told per request how to fail (`[[fake primary=429 fb1=ok fb2=ok]]`, modes `ok|429|500|400|hang|break2`),
records every request body (`GET /_requests?contains=`), and records Langfuse / OTLP ingestion
(`GET /_ingested?contains=`). A prompt with `[[varied-list:N:seed]]` (and no judge tool or structured output)
gets a JSON list of N distinct, deterministic Vietnamese questions (`fakes/llm_fake/server.py:252`), which
`contexts/ai/ai/scripts/generate_cases.py` uses. `standing.yaml` builds and runs it as service `llm-fake`, publishes it
on `127.0.0.1:${LLM_FAKE_HOST_PORT:-18099}` and switches ai to:

| Setting | Value |
|---|---|
| `CHAT_BACKEND` / `CHAT_MODEL` / `CHAT_FALLBACK_MODELS` | `llm_router` / `openai:primary` / `openai:fb1,openai:fb2` |
| `OPENAI_BASE_URL` / `OPENAI_API_KEY` | `http://llm-fake:8099/v1` / `fake` |
| `CHAT_FIRST_TOKEN_TIMEOUT_SECONDS` / `LLM_MAX_RETRIES` | 2 / 1 (the default: the SDK's own retry; the chain walks each target once) |
| `LLM_BREAKER_FAILURE_THRESHOLD` / `LLM_BREAKER_COOLDOWN_SECONDS` | 1000 / 5: the breaker state is shared by every scenario, so it stays effectively off; unit tests cover it |
| `CHAT_SYSTEM_PROMPT` / `CHAT_HISTORY_MAX_TURNS` | a fixed e2e prompt / 4 |
| `QUOTA_CHAT_REPLIES_PER_WINDOW` | 15; the quota steps read it from the container, and it must stay below `RATE_LIMIT_PRINCIPAL_PER_MINUTE`; the quota is always on, counted in Redis |
| `RATE_LIMIT_PRINCIPAL_PER_MINUTE` | 200, because the tag taxonomy scenarios send about 70 calls with a few API keys within seconds; the gRPC and per-principal HTTP rate limits are always on, in Redis |

Bring it up (stack already running):

    DC=~/.cache/agora-env/<env>/dc.sh
    $DC up -d --build llm-fake
    $DC up -d --no-deps ai        # recreates ai with the new env
    curl -s localhost:18099/healthz    # {"status": "ok"}

The tests find the fake at `LLM_FAKE_URL` (default `http://localhost:18099`) and ai's logs in
the container named by `AI_CONTAINER` (default `agora-ai-1`); `agora_env.py e2e` sets both.

### Langfuse variant

Only the trace scenario needs it, and it applies it itself: `llm-fake-langfuse.override.yaml` is
passed as an extra `-f` to `up -d --no-deps ai`, and teardown recreates ai without it.
The recreated ai is why the scenario is `@destructive`.

### Langfuse local variant (change add-langfuse-llm-observability)

`langfuse-local.override.yaml` points ai at the real self-hosted Langfuse (`http://langfuse-web:3000`, host
`http://localhost:3030`) instead of the fake's ingestion endpoint. `ai/llm_judge.feature` applies it itself
(`up -d --no-deps ai` with the extra `-f`, `--profile langfuse` for the stack) and teardown recreates ai
without it. It is not part of the standing suite (machine budget); run it with `-m langfuse`:

    DC=~/.cache/agora-env/<env>/dc.sh
    $DC --profile langfuse up -d langfuse-web langfuse-worker
    e2e/.venv/bin/pytest -m langfuse e2e/tests/e2e/step_definitions/test_llm_judge.py

The steps read Langfuse at `LANGFUSE_URL` (default `http://localhost:3030`) with the dev key pair and run
`langfuse-setup` and the experiment through `$DC --profile langfuse run --rm`.
`LANGFUSE_EXPERIMENT_GATEWAY_URL` (default `http://gateway:8080`) is the gateway as seen from inside the compose network.

### Unit tests for the fake

    e2e/.venv/bin/pytest -p no:cacheprovider e2e/unit/test_llm_fake.py -q
    e2e/.venv/bin/pytest -p no:cacheprovider e2e/fakes/llm_fake/tests -q

## The embedding fake (changes add-platform-modelserve, add-hybrid-retrieval-platform)

`e2e/fakes/tei_fake/` is a stdlib-only, deterministic stand-in for Hugging Face TEI: `POST /embed`
(dim 384, a hashed bag of concepts, so overlapping texts are closer and `<stem>zalias` equals `<stem>`),
`POST /rerank` (token overlap), a canned vLLM (`/v1/chat/completions`, `/generate`) and a request log
(`GET /_requests?contains=&kind=`). `[[fake status=500]]`, `[[fake delay=3000]]`, `[[fake rerank=reverse]]`,
`[[fake rerank_status=500]]` in a text or query drive the failure scenarios. The base compose
(`infra/compose/services.yaml`) builds `tei-fake` and `modelserve` (Redis DB 4 is set there). `standing.yaml`
publishes them on host ports `${TEI_FAKE_HOST_PORT:-18110}` and `${MODELSERVE_HOST_PORT:-18100}`, sets
`MAX_QUEUE_DEPTH=10` on the router so that the backpressure scenario can fill it, and sets `MODEL_SERVER_URL` on
`search` and search-indexer. `HYBRID_SEMANTIC_MIN_SCORE=0.3` fits the fake: a one-concept query against a
document with N concepts scores about 1/sqrt(N), and the service default 0.6 is tuned for bge-small.

## Environment per test group

Each row lists what a group needs on top of the base stack (infra plus the services, the buyer
app on :3000 and the seller/admin apps on :3001/:3002) with `standing.yaml`. `DC` is the stack's compose wrapper
(`docker compose -p <project> -f compose.yaml -f e2e/compose/standing.yaml`, run from the workspace root);
`EXTRA` is the group's overlay list, given to every `DC` call and exported as part of `DC_WRAPPER`
so scenarios that recreate a service keep it. After recreating a service, `docker restart
<gateway container>` and wait ~10 s. Restore each recreated service without the overlay afterwards
(`DC up -d --no-build --no-deps --force-recreate <svc>`). Run each file one at a time:
`python tools/asdlc/gate_digest.py run --cwd . -- "<e2e env> python -m pytest -q e2e/tests/e2e/step_definitions/<file>"`,
where `<e2e env>` names the project's containers (`POSTGRES_CONTAINER`, `REDIS_CONTAINER`,
`TEAM_*`/`UIF_*`/`PLP_*` names, `STACK_NETWORK`, `ANALYTICS_VOLUME`, `FEATURESTORE_VOLUME`,
`KAFKA_BROKERS=localhost:19092`, `DC_WRAPPER`) and, on a project not named `agora`,
`UIF_COMPOSE_PROJECT=<project>`.

| Group | Test files | Services | Overlays | Env vars | Seed step | Run |
|---|---|---|---|---|---|---|
| GA4 purchase relay | `test_ga4_purchase_relay.py`, `test_ga4_relay_claim.py` | redpanda, redis, gateway, identity, listing, ai, order, payment, promotion, `ga4-relay` | `ga4-relay-e2e.override.yaml` on `ga4-relay`; `account-deletion.override.yaml` on `identity` for the claim file | `GA4_MOCK_PORT=18120` | - | both files (~1 min) |
| LLM routing | `test_apr_prompt.py`, `test_apr_quota.py`, `test_apr_routing.py`, `test_apr_tracing.py`, `test_ar2_stream_lifetime.py` | `llm-fake`, ai | - | `LLM_FAKE_URL` (default `http://localhost:18099`) | - | each file |
| UI failure paths (uif) | `test_uif_foundation.py`, `test_uif_pdp.py` | base stack, seller app | - | `UIF_COMPOSE_PROJECT=<project>`, `UIF_<SERVICE>_CONTAINER` | - | each file (stops and restores real containers) |
| Payment ledger | `test_d2_seller_orders_money.py`, `test_plp_payout_holdback.py`, `test_plp_refund_deduction.py` | base stack | - | `PLP_*_CONTAINER` | - | each file |
| GA4 export import | `test_ga4_export_import.py` | `analytics` | `ga4-fixture.override.yaml` on `analytics` | `ANALYTICS_CONTAINER`, `WAREHOUSE_DB_PATH=/data/analytics.duckdb` | - | the file |
| Search tombstones | `test_srm_deletes.py` | search-indexer | - | - | - | the file |
| Metrics | `test_cockpit_metrics.py`, `test_session_revocation.py` | `prometheus`, `otel-collector` (profile `observability`: name them in `up`, with `OTEL_ENABLED=true` for the gateway) | - | `PROMETHEUS_URL` (default `http://localhost:9090`) | - | each file; the denylist expiry scenario can fail right after a gateway restart, rerun the file |
| Git-backed checks | `test_promotion_admin_vouchers.py` | base stack | - | - | - | run from a git checkout (the tests shell out to `git`) |
| Seller categories | `test_seller.py` | base stack, seller app | - | - | `docker exec -i <postgres container> psql -U listing_svc -d listing_db < e2e/scripts/seed_base_categories.sql` (inserts the base categories, `ON CONFLICT DO NOTHING`, touches nothing else) | the file |
| UI catalogue | `test_ui_components.py` | base stack, buyer app under `next dev` (`/dev/ui` only exists there) | - | `BASE_URL=http://localhost:<dev port>` | `cd apps/buyer && NEXT_PUBLIC_GATEWAY_URL=http://localhost:8080 GATEWAY_URL=http://localhost:8080 NEXT_PUBLIC_MEDIA_BASE_URL=http://localhost:9000/listing-images npm run dev -- -p <dev port>` | the file |
| Modelserve, hybrid search, assistant grounding | `test_modelserve.py`, `test_hybrid_retrieval.py`, `test_assistant_grounding.py` | qdrant, `tei-fake`, `modelserve`, `search`, search-indexer, ai | - | `MODELSERVE_URL` (default `http://localhost:18100`), `MS_ROUTER_CONTAINER` | - | each file |
| MLflow registry | `test_model_registry.py` | `postgres-mlflow`, `minio`, `mlflow` | none | `MLFLOW_CONTAINER`, `MODELREGISTRY_COMPOSE_PROJECT=<project>` | `DC run --rm --no-deps minio-init` | the file |
| Recsys and featurestore jobs | `test_rss_serving_safeguards.py`, `test_fia_item_attributes.py`, `test_fsd_governed_datasets.py`, `test_fsm_materialization.py`, `test_mlr_ml_recsys.py`, `test_ofb.py`, `test_recsys_auto_train.py`, `test_rgp_generation_publish.py`, `test_rss_recommendation_attribution.py`, `test_ssa_serving_switch_atomicity.py` | the modelserve row plus the MLflow row, redis published on the host, `recsys-nearline` | - | `FSM_REDIS_PORT=6379` (the stack's Redis host port), `RECSYS_IMAGE`, `FEATURESTORE_IMAGE`, `ANALYTICS_VOLUME`, `FEATURESTORE_VOLUME`, `FILE_TIMEOUT` >= 2400 s | one serving generation: `DC --profile featurestore run --rm --no-deps featurestore`, `DC --profile featurestore run --rm --no-deps featurestore-dataset`, `DC --profile jobs run --rm --no-deps recsys` | each file |
