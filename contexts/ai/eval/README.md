# eval

Go gRPC service that owns the **LLM evaluation and labeling** bounded context of the assistant (OpenSpec change `eval-labeling-service`, initiative `llm-eval-platform`): Langfuse trace snapshots, labeling batches and blind queues with controls, labeler reliability, judge agreement and score write-back, review items, buyer feedback, behaviour labels and L1 run history. It runs in the root compose (`eval`, gRPC `:50067`, Prometheus `/metrics` on HTTP `:9467` scraped by job `eval`, no host port published), has no cluster manifest (`cluster: none` in `units.yaml`), and owns its Postgres database `eval_db` (Rule 3, database per service).

Go 1.26, a package tree of the root module (`go.mod` at the repository root, ADR-0023). The image is built by `infra/docker/go.Dockerfile` with `UNIT=contexts/ai/eval`.

## Contract

`platform.eval.v1` (contract in `contracts`, stubs in `packages/go/gen`):

| Service | RPCs | Authorization |
|---|---|---|
| `LabelingService` | `NextTask`, `SubmitLabel` | scope `eval.label` (roles `labeler`, `admin`) |
| `EvalAdminService` | `CreateBatch`, `GetBatchReport`, `ListLabelerStats`, `GetJudgeAgreement`, `ListReviewItems`, `ResolveReviewItem` | scope `eval.admin` |
| `EvalAdminService` | `RecordEvalRun` | scope `eval.run`, service principal `service-ai` only |
| `FeedbackService` | `RecordAssistantFeedback` | scope `ai:use` |

A refused form names its reason and the wrong field in an ErrorInfo detail of the domain `eval` (`contracts/testdata/refusal-reasons.json`). A failed review item needs a `reason_code`; the note is at most 500 characters and required for `OTHER`.

Handlers live in `internal/rpc` and are registered on the gRPC server by `internal/app/app.go`. Every list RPC pages with `page_size` (≤ 100) and `page_token`. Tasks are blind: no verdict, source, arm, model or control marker reaches a labeler.

Consumes: Langfuse public API (`internal/langfuse`: trace reads, score write and delete), identity `ConsentLookupService.GetUserConsent` as `service-eval` with `consent.read` and purpose `CONSENT_PURPOSE_ANALYTICS` (`internal/identity`, generated from `platform/identity/v1` and `platform/events/v1`), the `UserErased` event on `KAFKA_IDENTITY_TOPIC` (default `identity.events`, consumer group `KAFKA_ERASURE_GROUP`, default `eval.erasure`, dead letters to `identity.events.eval.dlq`: an undecodable event or a `UserErased` without a user or event id is counted in `eval_erasure_malformed_total` and parked at once, a store failure after the retry budget; `internal/erasure`) and `tracking_events.parquet`, the Parquet export of `analytics`, in `EVAL_ANALYTICS_EXPORT_DIR` (`internal/analytics/parquet.go`: the columns `event_type`, `principal_id`, `placement_id` and `impression_id`; a `click` with placement `assistant.suggestions` is a card click). The contract file `contexts/analytics/analytics/internal/export/testdata/assistant_cards.parquet` is written by the export of `analytics` and read by the tests here.

Workers, started by `internal/app` and stopped after the gRPC server drains: snapshot poller (`internal/snapshot`), review selector (`internal/review`), score write-back (`internal/writeback`), labeler reliability refresh (`RefreshLabelerStats`, fills `eval_labeler_stats` for the dashboard view) and pending buyer-vote resolution (attach to the snapshot, drop on owner mismatch, delete after `EVAL_PENDING_FEEDBACK_TTL`) every `EVAL_LANGFUSE_POLL_INTERVAL`, retention sweep (`internal/retention`, real traces older than `EVAL_REAL_LABEL_RETENTION_DAYS` by snapshot or, for review rows without a snapshot, by the review item's trace time; the review selector also never copies a trace older than that cutoff) every `EVAL_RETENTION_SWEEP_INTERVAL`, consent-withdrawal sweep (`internal/consent`, deletes the user's covert labels, pending votes, buyer feedback and behaviour rows) every `EVAL_CONSENT_SWEEP_INTERVAL`, behaviour-label pull (`internal/analytics`) every `EVAL_ANALYTICS_PULL_INTERVAL`, plus the `UserErased` consumer. `CreateBatch` with a gold ratio above 0 copies every gold-pool item not drawn (hand-written synthetic traces with metadata `gold_verdict`/`gold_criterion`, and consensus items) into `eval_items` as kind `gold` with `expected_verdict`. With a double ratio above 0 and an audience other than real it also draws that share of `size` from the remaining synthetic traces and stores them as kind `double`; every labeler's queue gets them. `GetBatchReport` returns `shortfall_gold` and `shortfall_double`, both 0 until a labeler has built a queue. `CreateBatch` reads each drawn trace's `user_hmac` from the snapshot, then in the transaction that inserts the batch takes the shared ingest lock (`LockUserForIngest`, the lock `UserErased` takes exclusively) once per distinct non-empty `user_hmac`, in sorted order, and skips every item and double whose user has an erasure tombstone; gold and consensus items carry no buyer and are never skipped. A batch can therefore hold fewer ordinary items than the requested `size`: the shortfall is the requested size minus `GetBatchReport.size`, which counts stored ordinary items.

Three flows run as named steps, and a failure names the step: the `UserErased` consumer returns `erasure step <name>` (or `begin erasure`, `commit erasure`) to the retry and dead-letter log (`internal/erasure/steps.go`), `CreateBatch` logs `create batch failed` with `step` and the cause while the caller still gets a fixed message (`internal/rpc/createbatch.go`), and the behaviour-label pull logs `analytics pull failed` with `pull step <name>` (`internal/analytics/analytics.go`).

## Data

Database `eval_db` (role `eval_app`, which reads and writes rows only) on the stack's shared Postgres. Two migrations, `contexts/ai/migrations/eval/0001_init` and `0002_review_codes_checks` (the code of a rejection and CHECKs for the codes and text limits), create the schema: trace snapshots (with hand-written `gold_verdict` and `gold_criterion`), batches, items, judge scores, tasks, labels, write-backs, review items, buyer feedback, behaviour, A/B daily aggregates (a NULL p95 latency or token cost means that no trace carried the figure), L1 runs, pending buyer votes, labeler stats and weights, the score purge queue, processed erasure events, and erased-buyer tombstones (`eval_erased_users`, HMAC user id only, plus `eval_review_items.user_hmac`) and the review item's trace time (`eval_review_items.trace_ts`). A `UserErased` buyer gets a tombstone in the erasure transaction; the snapshot poller and review selector skip traces of a tombstoned HMAC user, checking it under a per-user advisory lock in the same transaction as the insert, so an in-flight poll cannot recreate data after erasure commits. `eval_tasks.batch_id` has no foreign key to `eval_batches`: it would check the same batch row once per task and slow down the first `NextTask` of a labeler. The code that builds a queue locks the batch row once instead, and batches are never deleted by the service. Delete the tasks first when you delete a batch by hand.

Dashboard read contract: schema `eval_dash` with views `l1_pass_rate`, `judge_pass_rate`, `judge_human_agreement`, `labeler_reliability` (pseudonym only) and `ab_arm_metrics`. The migrations create the views only. `infra/compose/postgres-init/10-create-service-databases.sh` creates the schema and the role `eval_ro` (LOGIN, SELECT on those views only) together with `eval_db`; its password is `EVAL_RO_PASSWORD` of the Postgres container (default `eval_ro_local`).

The service holds no migration. The image `agora-ai-migrations` (`infra/docker/migrations.Dockerfile`) applies the SQL as the role `eval_owner`, and exits non-zero on failure or a dirty state. `app.Run` never migrates.

## Metrics

`internal/metrics` registers `eval_l1_pass_rate{feature}`, `eval_labels_total{mode,source}` and `eval_erasure_malformed_total`. `internal/app` adds the counters `eval_snapshot_skipped_total{reason}`, `eval_langfuse_poll_errors_total`, `eval_consent_sweep_errors_total`, `eval_analytics_pull_errors_total` and `eval_behaviour_rows_dropped_total{reason}`. No metric carries a user, labeler, trace or task id.

## Configuration

Loaded by the `packages/go` config (`internal/config/config.go`); every key is listed in `.env.example` (`make check-env UNIT=contexts/ai/eval` runs `TestEnvExampleInSync`): `GRPC_PORT` (required; compose sets `50067`), `METRICS_PORT` (default `9467`, HTTP `/metrics`), `GRPC_HOST`, `GRPC_REFLECTION_ENABLED`, `SHUTDOWN_GRACE`, `SHUTDOWN_DRAIN_DELAY`, `DATABASE_URL`, `DB_MAX_CONNS`, the `ENV`, `LOG_*` and `OTEL_*` groups, `KAFKA_BROKERS`, `KAFKA_IDENTITY_TOPIC`, `KAFKA_ERASURE_GROUP`, `LOG_KEY_FP_SECRET`, `UPSTREAM_IDENTITY_ADDR` (default `localhost:50053`), `LANGFUSE_BASE_URL`, `LANGFUSE_PUBLIC_KEY`, `LANGFUSE_SECRET_KEY`, and:

| Variable | Default |
|---|---|
| `EVAL_REAL_LABEL_RETENTION_DAYS` | `90` |
| `EVAL_MIN_GOLD_ACCURACY`, `EVAL_MIN_SELF_CONSISTENCY`, `EVAL_MIN_KAPPA`, `EVAL_MIN_CONTROL_SAMPLES` | `0.8`, `0.8`, `0.4`, `5` |
| `EVAL_LANGFUSE_POLL_INTERVAL`, `EVAL_CONSENT_SWEEP_INTERVAL`, `EVAL_ANALYTICS_PULL_INTERVAL`, `EVAL_RETENTION_SWEEP_INTERVAL` | `60s`, `24h`, `300s`, `1h` |
| `EVAL_PENDING_FEEDBACK_TTL` | `24h` (a buyer vote sent before its trace is snapshotted is kept pending this long) |
| `EVAL_REVIEW_SAMPLE_RATE` | `0.05` |
| `EVAL_ANALYTICS_EXPORT_DIR` | `/exports/analytics` |
| `EVAL_PSEUDONYM_KEY`, `EVAL_USER_HMAC_KEY` | none; required when `ENV` is staging or prod |

Health is served as `""` (readiness, follows Postgres) and `liveness`.

## Run locally

From the repo root (Postgres and the `agora_default` network come from the shared stack):

```bash
docker compose up -d --build eval      # runs eval-migrate first
```

A Postgres volume created before `eval_db` was added to `postgres-init` lacks the database: recreate it with `docker compose down -v`.

Standalone, against a migrated Postgres:

```bash
make proto   # writes packages/go/gen; once, and after a proto change
DATABASE_URL=postgres://... make run UNIT=contexts/ai/eval         # go run ./cmd/server
```

## Known gaps

- `add_to_cart_rate` of `ab_arm_metrics` is always 0: the buyer app sends `add_to_cart` on the product page without the id of the answer (`apps/buyer/src/features/cart/PurchaseContext.tsx`), so the event cannot be joined to a reply.
- `eval` is not deployed on the cluster, so the gateway's eval routes (`UPSTREAM_EVAL_ADDR`) work only in compose.
