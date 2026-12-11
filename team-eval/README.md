# team-eval

Go gRPC service that owns the **LLM evaluation and labeling** bounded context of the assistant (OpenSpec change `eval-labeling-service`, initiative `llm-eval-platform`): Langfuse trace snapshots, labeling batches and blind queues with controls, labeler reliability, judge agreement and score write-back, review items, buyer feedback, behaviour labels and L1 run history. It is a deployed service (compose: `team-eval-svc`, gRPC `:50067`, Prometheus `/metrics` on HTTP `:9467` scraped by job `team-eval`, no host port published) with its own Postgres database `eval_db` (Rule 3, database per service).

Go 1.26 (`go.mod`; the Dockerfile builds with `golang:1.26` and runs distroless as `nonroot`), module `github.com/buidangphuc/team-eval`.

## Contract

`platform.eval.v1` (vendored under `proto/`, stubs in `generated/`), pinned in `plans/llm-eval-platform/interfaces.md`:

| Service | RPCs | Authorization |
|---|---|---|
| `LabelingService` | `NextTask`, `SubmitLabel` | scope `eval.label` (roles `labeler`, `admin`) |
| `EvalAdminService` | `CreateBatch`, `GetBatchReport`, `ListLabelerStats`, `GetJudgeAgreement`, `ListReviewItems`, `ResolveReviewItem` | scope `eval.admin` |
| `EvalAdminService` | `RecordEvalRun` | scope `eval.run`, service principal `service-team-ai` only |
| `FeedbackService` | `RecordAssistantFeedback` | scope `ai:use` |

Handlers live in `internal/rpc`. Every list RPC pages with `page_size` (≤ 100) and `page_token`. Tasks are blind: no verdict, source, arm, model or control marker reaches a labeler.

Consumes: Langfuse public API (`internal/langfuse`: trace reads, score write and delete), identity `ConsentLookupService.GetUserConsent` as `service-team-eval` with `consent.read`, the `UserErased` event (`internal/erasure`) and the warehouse Parquet export (`internal/analytics`).

Workers: snapshot poller (`internal/snapshot`), score write-back (`internal/writeback`), review selector (`internal/review`), consent-withdrawal sweep (`internal/consent`), behaviour-label pull (`internal/analytics`), retention sweep (`internal/retention`).

## Data

Database `eval_db` (role `eval_svc`) on the stack's shared Postgres. Migrations are embedded in `internal/store/migrations` (`0001`..`0009`): trace snapshots, batches, items, judge scores, tasks, labels, write-backs, review items, buyer feedback, behaviour, A/B daily aggregates and L1 runs.

Dashboard read contract: schema `eval_dash` with views `l1_pass_rate`, `judge_pass_rate`, `judge_human_agreement`, `labeler_reliability` (pseudonym only) and `ab_arm_metrics`. Role `eval_ro` (LOGIN, SELECT on those views only) is created by the migrations with password `EVAL_RO_PASSWORD` (default `eval_ro_local`). Creating it needs `CREATEROLE` on `eval_svc`, which `platform-core/infra/postgres-init/10-create-service-databases.sh` grants together with `eval_db`.

`server migrate up` (reads `DATABASE_URL` and `EVAL_RO_PASSWORD`) applies the migrations and exits; `app.Run` never migrates.

## Metrics

`internal/metrics` registers `eval_l1_pass_rate{feature}`, `eval_labels_total{mode,source}` and `eval_erasure_malformed_total`. No metric carries a user, labeler, trace or task id.

## Configuration

Loaded by the go-sdk config (`internal/config/config.go`): `GRPC_PORT` (Dockerfile default `50067`), `METRICS_PORT` (default `9467`, HTTP `/metrics`), `GRPC_HOST`, `SHUTDOWN_GRACE`, `SHUTDOWN_DRAIN_DELAY`, `DATABASE_URL` and the `ENV`, `LOG_*` and `OTEL_*` groups. Migrations also read `EVAL_RO_PASSWORD`. Health is served as `""` (readiness, follows Postgres) and `liveness`.

## Run locally

From the repo root (Postgres and the `platform-core_default` network come from the shared stack):

```bash
docker compose up -d --build team-eval      # runs team-eval-migrate first
```

A Postgres volume created before `eval_db` was added to `postgres-init` lacks the database: recreate it with `docker compose down -v`.

Standalone, against a migrated Postgres:

```bash
make proto                                   # once, writes generated/
DATABASE_URL=postgres://... make run         # go run ./cmd/server
```

## Known gaps

- `internal/app` serves gRPC health and the `/metrics` handler (`internal/app/app.go:74`, `:78`) but does not yet register the `internal/rpc` services, start the workers or load the Langfuse, consent-lookup, HMAC (`EVAL_USER_HMAC_KEY`) and reliability-threshold settings, so the metrics stay at zero and the RPCs answer `Unimplemented`.
- `platform-e2e/compose/eval-labeling.override.yaml:5` maps the HTTP host port to container port `${EVAL_HTTP_CONTAINER_PORT:-8080}`, while the metrics server listens on `METRICS_PORT` (default `9467`, `internal/config/config.go:14`); the `EVAL_*` interval and key variables it sets (`:10`-`:18`) are not read by `internal/config` yet.
- No `.env.example` and no `TestEnvExampleInSync` in `internal/config`: `make check-env` passes without checking anything.
- Gateway routes (`UPSTREAM_EVAL_ADDR`) come with the change `eval-gateway-routes`; until then callers reach `team-eval-svc:50067` directly with minted principals.
