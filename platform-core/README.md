# platform-core

The shared foundation of the agora polyrepo. It is **not a service** and is not
deployed. The gRPC contract is not here: it is `contracts/` at the repository root. This directory owns:

| Owns | Where |
|---|---|
| The shared local **infra** (Postgres, Redis, Kafka-compatible broker, ...) | `infra/` |
| **Architecture docs and ADRs** (the rules) | `docs/`, `docs/ADR/` |
| The model registry library and the demo **seed tools** | `packages/py-modelregistry/`, `tools/` |

Bounded context: the local runtime and the rules. It holds no business logic
and no database of its own.

## Contract

`contracts/` defines the RPCs: 20 `.proto` files under
`contracts/platform/<domain>/v1/`.

| Proto package | Services defined |
|---|---|
| `common` | shared messages (incl. `Principal`), no service |
| `events` | `EventEnvelope` only, no service (see Events) |
| `identity` | `AuthService`, `AddressService`, `SessionService`, `PublicProfileService`, `AccountAdminService`, `PrivacyService`, `ConsentLookupService` |
| `listing` | `ListingService` |
| `search` | `SearchService` |
| `engagement` | `EngagementService` |
| `order` | `CartService`, `OrderService` |
| `payment` | `PaymentService` |
| `promotion` | `VoucherService`, `FlashSaleService`, `SubscriptionService`, `SponsoredService` |
| `chat` | `ChatService` |
| `notification` | `NotificationService` |
| `audit` | `AuditService` |
| `referral` | `ReferralService` |
| `sharing` | `SharingService` |
| `verification` | `VerificationService` |
| `ai` | `AIService` |
| `analytics` | `AnalyticsQueryService` |
| `recommendation` | `RecommendationService` |
| `eval` | `LabelingService`, `EvalAdminService`, `FeedbackService` (served by `eval`; handlers exist in `contexts/ai/eval/internal/rpc` but are not yet registered on the server, see `eval` README Known gaps) |

Authorization is **not** declared in the proto. Each serving repo enforces scopes
(`RequireScopes`) on the `Principal` forwarded as `x-principal-*` gRPC metadata
(ADR-0003, ADR-0006). Consumers are all other units; each generates its own code from `contracts` (ADR-0021).

Lint and breaking rules (`contracts/buf.yaml`): `STANDARD` lint with
`ENUM_ZERO_VALUE_SUFFIX` excepted; `FILE` breaking. Evolution is additive only: never
remove or renumber a field (`docs/CONTRACT_VERSIONING_GUIDE.md`, written in Vietnamese).

## Events

This repo defines only the wire envelope, `platform.events.v1.EventEnvelope`
(`contracts/platform/events/v1/events.proto`): `event_id`, `type` (fully qualified
proto name of the payload), `occurred_at`, `principal`, `traceparent`, `request_id`,
`payload` (bytes). Topic and key conventions are in ADR-0002 and ADR-0005 (for example
`listing.events`). It produces and consumes no events itself.

## Data

None owned. The local shared Postgres (`infra/`) is provisioned for the services:
one instance (`postgres:16-alpine`, host port 5432, superuser `postgres`/`postgres`).
`infra/postgres-init/10-create-service-databases.sh` runs once on first init of the
`pg_data` volume and creates, idempotently, one database and role per service:
`<svc>_db`, owner `<svc>_svc`, password `<svc>_pass`, for `identity listing search
engagement order payment chat notification promotion audit referral
verification`. To add a service, append it to that script's `SERVICES` list, then
`docker compose -f platform-core/infra/docker-compose.yaml down -v` and `up -d` again (init scripts do not re-run on an existing volume).
Table migrations live in each service repo, not here.

`infra/topics.txt` lists every Kafka topic. `redpanda-init` mounts it and creates them;
`platform-gitops/tests/test_config_agreement.py` fails when the topic job of the cluster differs.

## Configuration

This repo reads no application env vars. Local infra
defaults are fixed in `infra/docker-compose.yaml`:

| Service | Image | Host port(s) |
|---|---|---|
| postgres | `postgres:16-alpine` | 5432 |
| redis | `redis:7.4.11-alpine` | 6379 |
| qdrant | `qdrant/qdrant:v1.19.0-unprivileged` | 6333 (http), 6334 (grpc) |
| flipt (feature flags) | `flipt/flipt:v1.54.0` | 8083 (HTTP + UI) |
| redpanda (Kafka API) | `redpandadata/redpanda:v24.3.1` | 19092 (host), 9644 (admin); in-network `redpanda:9092` |
| kafka-ui (profile `observability`, off by default) | `provectuslabs/kafka-ui:v0.7.2` | 8088 |
| opensearch | `opensearchproject/opensearch:2.19.5` | 9200 |
| minio | `cgr.dev/chainguard/minio` (pinned by digest, same as localinfra) | 9000 (S3), 9001 (console); `minio-init` creates public-read bucket `listing-images`; `kyc-minio-init` (`docker-compose.services.yaml`) creates private SSE-S3 bucket `kyc-documents`; root `minioadmin`/`minioadmin` |
| mlflow | `ghcr.io/mlflow/mlflow:v3.18.2-full` | 5050 |
| langfuse-web / langfuse-worker (profile `langfuse`, off by default) | `langfuse/langfuse:4.88.0`, `langfuse/langfuse-worker:4.88.0` with dedicated `postgres-langfuse`, `clickhouse`, `redis-langfuse` and MinIO bucket `langfuse-events` (ADR-0019) | 3030 (UI + API); worker and stores have no host port |
| jaeger (profile `observability`) | `jaegertracing/all-in-one:1.57` | 16686 |
| prometheus (profile `observability`) | `prom/prometheus:v2.55.1` | 9090 |
| grafana (profile `observability`) | `grafana/grafana:11.0.0` | 3003; anonymous access and sign-up off; datasources `prometheus` and `EvalDB` (uid `eval-db`, role `eval_ro` on `eval_db`, password from `GRAFANA_EVAL_DB_PASSWORD`, default `eval_ro_local`); folder "LLM eval" provisioned read-only from `infra/observability/grafana/provisioning/dashboards/llm-eval/` (six dashboards) |
| otel-collector (profile `observability`) | `otel/opentelemetry-collector-contrib:0.104.0` | 4317 (OTLP gRPC), 4318 (OTLP HTTP), 8889 (metrics) |

The compose comment ties the Qdrant pin to the `qdrant-client` 1.19 used by consumers;
bump them together. There is no `.env.example` and no drift gate here.

## Run locally

Whole stack from the monorepo root (project name `platform-core`; includes
`platform-core/infra/docker-compose.yaml`):

```bash
docker compose up -d --build                        # infra + every service
docker compose --profile observability up -d        # plus Grafana, Prometheus, Jaeger, Kafka UI, OTel collector
docker compose --profile jobs run --rm platform-recsys
```

Infra only, from the repository root:

```bash
docker compose -f platform-core/infra/docker-compose.yaml up -d
docker compose -f platform-core/infra/docker-compose.yaml down      # keep volumes
docker compose -f platform-core/infra/docker-compose.yaml down -v   # DESTROYS all local data
```

Both paths use the same compose project network, `platform-core_default`.

## Build, test and lint

Requires `buf` (`brew install bufbuild/buf/buf`) and `docker`. The targets are in the root `Makefile`; run them from the repository root.

| Command | What it does |
|---|---|
| `make contract-lint` | `buf lint` in `contracts` |
| `make contract-breaking` | `buf breaking` against `HEAD` of the **monorepo git root**, `subdir=contracts` |
| `make contract-check` | `contract-lint` + `contract-breaking` + `dashboards-check`. This is the merge gate |
| `make dashboards-check` | `platform-core/infra/observability/check_dashboards.py`: Grafana dashboard and datasource rules (known datasource uids, `eval_dash` views only with `$__timeFilter`, no identity columns, ranges, refresh, `eval-db` limits and password reference); `PYTHON=` overrides `python3`. Unit tests: `cd platform-core/infra/observability && python3 -m pytest tests -q` |
| `make contract-proto` | lint, breaking, then `buf generate`: Go into `packages/go/gen`, Python, JVM and TypeScript into `contracts/gen` (both gitignored) |
| `make proto` | only the Go code, `packages/go/gen`, which every Go unit imports |

`buf generate` uses **remote BSR plugins** (`buf.build/...` in `contracts/buf.gen.yaml` and `buf.gen.languages.yaml`), so it
needs network. `contracts/gen` is a verification artifact.
The shared Go packages are `packages/go` in the root Go module (ADR-0023).

## Spec and verification

`contracts/FEATURES.yaml` is the manifest of the contract and SDK capabilities (schema in `platform-e2e/schemas/features.schema.json`).
Contract changes ride along with the OpenSpec change of the feature that needs them
(`openspec/changes/<id>` at the monorepo root, per the root README's ASDLC). Behaviour
is verified in `platform-e2e`: `make -C platform-e2e features-check` and
`make -C platform-e2e spec-check CHANGE=<id>`. See `docs/asdlc/ASDLC-v2.md`.

Proto change recipe: edit `contracts` additively, `make contract-check`, then
`make proto` for the Go units, `npm run proto` in any app and `make proto` in `team-ai`.

## Gotchas

- `packages/go/gen` and `contracts/gen` are gitignored and absent until `make proto` or `make contract-proto`.
- **The git root is the monorepo, not this directory.** Run `make contract-check` at the root;
  it needs a git history to compare with.
- `contracts` is the only place for `.proto` files (ADR-0021); `scripts/repo_doctor.py` fails on another one.
  The Go template covers every package; the web contract package lists what it uses under `paths` in its `buf.gen.yaml`.
- `contracts/wire_gates_test.sh` checks lint, breaking changes and renumbering;
  `contracts/consumer_codegen_test.sh` generates and builds every consumer (run `npm ci` once at the repository root first).
- Every compose image is pinned to a tag (`cgr.dev/chainguard/minio` to a digest, `mc` to `bitnamilegacy/minio-client`).
- Postgres, MinIO and Grafana use default dev credentials; local only.
- Docs mix languages: `CONTRACT_VERSIONING_GUIDE.md` is Vietnamese.

## Known gaps

- `docs/ARCHITECTURE.md` still carries a "NOT here (Phase 0)" section.
- The seed tools (`tools/seed-marketplace.sh`, `tools/seed_full_marketplace.py`) need the full
  stack and the gateway on `:8080`.

## Docs and ADRs

Rules live in the monorepo root `AGENTS.md`. Start with `docs/ARCHITECTURE.md` (3 rules)
and `docs/AGENT_GUIDE.md`. Other docs: `CONTEXT_MAP` (data in the root `units.yaml`), `DATA_ARCHITECTURE`,
`SECURITY_AND_RELIABILITY`,
`CONTRACT_VERSIONING_GUIDE`, `TAG_CLASSIFIER_AND_FILTER_ENRICHMENT`, `UI_SYSTEM_DESIGN`.

| ADR | Title | Status |
|---|---|---|
| 0001 | Proto distribution (pin + local-generate) | Accepted |
| 0002 | Async broker (Kafka only) | Accepted, amended 2026-12-23 |
| 0003 | Auth model (Principal + scopes) | Accepted |
| 0004 | Observability (OpenTelemetry) | Accepted |
| 0005 | Search read-model (OpenSearch) | Accepted |
| 0006 | RS256 + JWKS issuer/verifier split | Accepted |
| 0007 | Durable purchase saga + compensation | Accepted |
| 0008 | Inventory reservation model | Accepted |
| 0009 | Payment to Order event integration | Accepted |
| 0010 | Service-to-service zero-trust (interim) | Accepted (interim) |
| 0011 | Model serving (platform-modelserve) | Accepted |
| 0012 | Recommendation placement engine | Accepted |
| 0013 | Seller demand forecasting (platform-forecast) | Accepted |
| 0014 | Model registry and promotion gate | Superseded by ADR-0017 |
| 0015 | Feature store materialization (platform-featurestore as a batch job) | Accepted |
| 0016 | Go service convention and SDK distribution | Accepted |
| 0017 | Unified model registry and publish gate | Accepted |
