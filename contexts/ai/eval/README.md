# team-eval

Go gRPC service that owns the **LLM evaluation and labeling** bounded context of the assistant (OpenSpec change `eval-labeling-service`, initiative `llm-eval-platform`): Langfuse trace snapshots, labeling batches and blind queues with controls, labeler reliability, judge agreement and score write-back, review items, buyer feedback, behaviour labels and L1 run history. It is a deployed service (compose: `team-eval-svc`, gRPC `:50067`, Prometheus `/metrics` on HTTP `:9467` scraped by job `team-eval`, no host port published) with its own Postgres database `eval_db` (Rule 3, database per service).

Go 1.26 (`go.mod`; the Dockerfile builds with `golang:1.26` and runs distroless as `nonroot`), module `github.com/buidangphuc/team-eval`.

## Contract

`platform.eval.v1` (contract in `platform-core/packages/proto`, stubs in `generated/`), pinned in `plans/llm-eval-platform/interfaces.md`:

| Service | RPCs | Authorization |
|---|---|---|
| `LabelingService` | `NextTask`, `SubmitLabel` | scope `eval.label` (roles `labeler`, `admin`) |
| `EvalAdminService` | `CreateBatch`, `GetBatchReport`, `ListLabelerStats`, `GetJudgeAgreement`, `ListReviewItems`, `ResolveReviewItem` | scope `eval.admin` |
| `EvalAdminService` | `RecordEvalRun` | scope `eval.run`, service principal `service-team-ai` only |
| `FeedbackService` | `RecordAssistantFeedback` | scope `ai:use` |

Handlers live in `internal/rpc` and are registered on the gRPC server by `internal/app/app.go`. Every list RPC pages with `page_size` (≤ 100) and `page_token`. Tasks are blind: no verdict, source, arm, model or control marker reaches a labeler.

Consumes: Langfuse public API (`internal/langfuse`: trace reads, score write and delete), identity `ConsentLookupService.GetUserConsent` as `service-team-eval` with `consent.read` and purpose `CONSENT_PURPOSE_ANALYTICS` (`internal/identity`, generated from `platform/identity/v1` and `platform/events/v1`), the `UserErased` event on `KAFKA_IDENTITY_TOPIC` (default `identity.events`, consumer group `KAFKA_ERASURE_GROUP`, default `team-eval-erasure`, dead letters to `identity.events.team-eval.dlq`: an undecodable event or a `UserErased` without a user or event id is counted in `eval_erasure_malformed_total` and parked at once, a store failure after the retry budget; `internal/erasure`) and the warehouse Parquet export in `EVAL_ANALYTICS_EXPORT_DIR` (`internal/analytics`).

Workers, started by `internal/app` and stopped after the gRPC server drains: snapshot poller (`internal/snapshot`), review selector (`internal/review`) and score write-back (`internal/writeback`) and pending buyer-vote resolution (attach to the snapshot, drop on owner mismatch, delete after `EVAL_PENDING_FEEDBACK_TTL`) every `EVAL_LANGFUSE_POLL_INTERVAL`, retention sweep (`internal/retention`, real traces older than `EVAL_REAL_LABEL_RETENTION_DAYS` by snapshot or, for review rows without a snapshot, by the review item's trace time; the review selector also never copies a trace older than that cutoff) every `EVAL_RETENTION_SWEEP_INTERVAL`, consent-withdrawal sweep (`internal/consent`, deletes the user's covert labels, pending votes, buyer feedback and behaviour rows) every `EVAL_CONSENT_SWEEP_INTERVAL`, behaviour-label pull (`internal/analytics`) every `EVAL_ANALYTICS_PULL_INTERVAL`, plus the `UserErased` consumer. `CreateBatch` with a gold ratio above 0 copies every gold-pool item not drawn (hand-written synthetic traces with metadata `gold_verdict`/`gold_criterion`, and consensus items) into `eval_items` as kind `gold` with `expected_verdict`. `CreateBatch` reads each drawn trace's `user_hmac` from the snapshot, then in the transaction that inserts the batch takes the shared ingest lock (`LockUserForIngest`, the lock `UserErased` takes exclusively) once per distinct non-empty `user_hmac`, in sorted order, and skips every item and double whose user has an erasure tombstone; gold and consensus items carry no buyer and are never skipped. A batch can therefore hold fewer ordinary items than the requested `size`: the shortfall is the requested size minus `GetBatchReport.size`, which counts stored ordinary items.

Three flows run as named steps, and a failure names the step: the `UserErased` consumer returns `erasure step <name>` (or `begin erasure`, `commit erasure`) to the retry and dead-letter log (`internal/erasure/steps.go`), `CreateBatch` logs `create batch failed` with `step` and the cause while the caller still gets a fixed message (`internal/rpc/createbatch.go`), and the behaviour-label pull logs `analytics pull failed` with `pull step <name>` (`internal/analytics/analytics.go`).

## Data

Database `eval_db` (role `eval_svc`) on the stack's shared Postgres. One initial migration, `internal/store/migrations/0001_init.{up,down}.sql`, is embedded and creates the whole schema: trace snapshots (with hand-written `gold_verdict` and `gold_criterion`), batches, items, judge scores, tasks, labels, write-backs, review items, buyer feedback, behaviour, A/B daily aggregates, L1 runs, pending buyer votes, labeller weights, the score purge queue, processed erasure events, and erased-buyer tombstones (`eval_erased_users`, HMAC user id only, plus `eval_review_items.user_hmac`) and the review item's trace time (`eval_review_items.trace_ts`). A `UserErased` buyer gets a tombstone in the erasure transaction; the snapshot poller and review selector skip traces of a tombstoned HMAC user, checking it under a per-user advisory lock in the same transaction as the insert, so an in-flight poll cannot recreate data after erasure commits.

Dashboard read contract: schema `eval_dash` with views `l1_pass_rate`, `judge_pass_rate`, `judge_human_agreement`, `labeler_reliability` (pseudonym only) and `ab_arm_metrics`. Role `eval_ro` (LOGIN, SELECT on those views only) is created by the migration with password `EVAL_RO_PASSWORD` (default `eval_ro_local`). Creating it needs `CREATEROLE` on `eval_svc`, which `platform-core/infra/postgres-init/10-create-service-databases.sh` grants together with `eval_db`.

`server migrate up` (reads `DATABASE_URL` and `EVAL_RO_PASSWORD`) applies the migrations and exits; `app.Run` never migrates.

## Metrics

`internal/metrics` registers `eval_l1_pass_rate{feature}`, `eval_labels_total{mode,source}` and `eval_erasure_malformed_total`. No metric carries a user, labeler, trace or task id.

## Configuration

Loaded by the go-sdk config (`internal/config/config.go`); every key is listed in `.env.example` (`make check-env UNIT=contexts/ai/eval` runs `TestEnvExampleInSync`): `GRPC_PORT` (Dockerfile default `50067`), `METRICS_PORT` (default `9467`, HTTP `/metrics`), `GRPC_HOST`, `SHUTDOWN_GRACE`, `SHUTDOWN_DRAIN_DELAY`, `DATABASE_URL`, the `ENV`, `LOG_*` and `OTEL_*` groups, `KAFKA_BROKERS`, `KAFKA_IDENTITY_TOPIC`, `KAFKA_ERASURE_GROUP`, `LOG_KEY_FP_SECRET`, `UPSTREAM_IDENTITY_ADDR` (default `localhost:50053`), `LANGFUSE_BASE_URL`, `LANGFUSE_PUBLIC_KEY`, `LANGFUSE_SECRET_KEY`, and:

| Variable | Default |
|---|---|
| `EVAL_REAL_LABEL_RETENTION_DAYS` | `90` |
| `EVAL_MIN_GOLD_ACCURACY`, `EVAL_MIN_SELF_CONSISTENCY`, `EVAL_MIN_KAPPA`, `EVAL_MIN_CONTROL_SAMPLES` | `0.8`, `0.8`, `0.4`, `5` |
| `EVAL_LANGFUSE_POLL_INTERVAL`, `EVAL_CONSENT_SWEEP_INTERVAL`, `EVAL_ANALYTICS_PULL_INTERVAL`, `EVAL_RETENTION_SWEEP_INTERVAL` | `60s`, `24h`, `300s`, `1h` |
| `EVAL_PENDING_FEEDBACK_TTL` | `24h` (a buyer vote sent before its trace is snapshotted is kept pending this long) |
| `EVAL_REVIEW_SAMPLE_RATE` | `0.05` |
| `EVAL_ANALYTICS_EXPORT_DIR` | `/exports/analytics` |
| `EVAL_PSEUDONYM_KEY`, `EVAL_USER_HMAC_KEY` | none; required when `ENV` is staging or prod |
| `EVAL_RO_PASSWORD` | `eval_ro_local` (read by `migrate up`) | Health is served as `""` (readiness, follows Postgres) and `liveness`.

## Run locally

From the repo root (Postgres and the `platform-core_default` network come from the shared stack):

```bash
docker compose up -d --build team-eval      # runs team-eval-migrate first
```

A Postgres volume created before `eval_db` was added to `postgres-init` lacks the database: recreate it with `docker compose down -v`.

Standalone, against a migrated Postgres:

```bash
make proto UNIT=contexts/ai/eval                                   # once, writes generated/
DATABASE_URL=postgres://... make run UNIT=contexts/ai/eval         # go run ./cmd/server
```

## Known gaps

- `CreateBatch` does not fix double items at creation (`queue.DrawDoubles`, `internal/queue/queue.go:122`, has no caller) and `GetBatchReport` returns `shortfall_gold` and `shortfall_double` as 0 (`internal/store/items.go:154`), so EC-01, EC-04, EC-05, EC-22 and EC-26 are not met end to end.
- Gateway routes (`UPSTREAM_EVAL_ADDR`) come with the change `eval-gateway-routes`; until then callers reach `team-eval-svc:50067` directly with minted principals.
