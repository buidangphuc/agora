# Local infra

The compose stack: `infra.yaml` (shared infra), `services.yaml` (every unit), `topics.txt` and `postgres-init/`.
The root `compose.yaml` includes both files and names the project `agora`. Production never uses these files.

## Data

One shared Postgres for the services:
one instance (`postgres:16-alpine`, host port 5432, superuser `postgres`/`postgres`).
`infra/compose/postgres-init/10-create-service-databases.sh` runs once on first init of the
`pg_data` volume. For each of `identity listing search engagement order payment chat notification promotion audit referral
verification eval shop` it creates the database `<svc>_db` and three roles. The local passwords are fixed: `<role>_pass`.

| Role | Used by | Rights |
|---|---|---|
| `<svc>_owner` | nobody logs in as it | owns the database and its tables |
| `<svc>_migrator` | the job `<svc>-migrate` | acts as `<svc>_owner` |
| `<svc>_app` | the service | reads and writes rows; cannot change the schema or empty a table |

`eval_ro` also exists for the dashboards. It reads the views of the schema `eval_dash` only. Its password is `EVAL_RO_PASSWORD`
of the `postgres` container (default `eval_ro_local`).

To add a service, append it to the `SERVICES` list of that script, then run
`docker compose --profile '*' down -v` and `docker compose up -d`. Init scripts do not run again on an existing volume, so a volume
from before these roles needs the same reset.

The SQL is in `contexts/<context>/migrations/<svc>`. The image `agora-<context>-migrations` (`infra/docker/migrations.Dockerfile`)
holds the up files of one context and the runner; the `*.down.sql` files are for tests and stay out. The job `<svc>-migrate` runs it with `<svc>` as its only argument, before the service starts.
From the host, `DATABASE_URL='postgres://audit_migrator:audit_migrator_pass@localhost:5432/audit_db?sslmode=disable' make migrate UNIT=contexts/audit/audit`
does the same without an image.

### Databases from before the single initial migrations

The migrations of each database were joined into one initial file (`0001_init`, or `0001_initial` for `order` and `promotion`). A database that ran the older files is at a higher version, and its migrate job fails
with `no migration found for version`. A database that stopped at version 1 of a longer chain gets no error, but misses tables and columns. No upgrade exists, because no database holds real data:
create every local database again. The commands delete all local data of the stack, also images, search index and topics, because these name rows that are gone.

```bash
docker compose --profile '*' down -v
docker compose up -d --build
```

`--build` matters: an old `agora-<context>-migrations:local` image still holds the old files. An environment of `agora_env.py` has volumes of its own: `e2e/.venv/bin/python tools/devenv/agora_env.py down <env>`, then `up` again.
For the kind cluster see `infra/cluster/README.md`, "Databases from before the single initial migrations".

`postgres-mlflow` (database of MLflow) and `postgres-langfuse` (profile `langfuse`) are separate instances without a host port.

`infra/compose/topics.txt` lists every Kafka topic. `redpanda-init` mounts it and creates them;
`infra/gitops/tests/test_config_agreement.py` fails when the topic job of the cluster differs.

## Configuration

Local infra
defaults are fixed in `infra/compose/infra.yaml`:

| Service | Image | Host port(s) |
|---|---|---|
| postgres | `postgres:16-alpine` | 5432 |
| redis | `redis:7.4.11-alpine` | 6379 |
| qdrant | `qdrant/qdrant:v1.19.0-unprivileged` | 6333 (http), 6334 (grpc) |
| flipt (feature flags) | `flipt/flipt:v1.54.0` | 8083 (HTTP + UI) |
| redpanda (Kafka API) | `redpandadata/redpanda:v24.3.1` | 19092 (host), 9644 (admin); in-network `redpanda:9092` |
| kafka-ui (profile `observability`, off by default) | `provectuslabs/kafka-ui:v0.7.2` | 8088 |
| opensearch | `opensearchproject/opensearch:2.19.5` | 9200 |
| minio | `cgr.dev/chainguard/minio` (pinned by digest, same as localinfra) | 9000 (S3), 9001 (console); `minio-init` creates public-read bucket `listing-images`, the read-by-object buckets `shop-images` and `review-pictures` and the private buckets `mlflow-artifacts` and `langfuse-events`; `kyc-minio-init` (`infra/compose/services.yaml`) creates the private SSE-S3 buckets `kyc-documents`, `dispute-evidence` and `hidden-pictures`; root `minioadmin`/`minioadmin` |
| mlflow | `ghcr.io/mlflow/mlflow:v3.18.2-full` | 5050 |
| langfuse-web / langfuse-worker (profile `langfuse`, off by default) | `langfuse/langfuse:4.88.0`, `langfuse/langfuse-worker:4.88.0` with dedicated `postgres-langfuse`, `clickhouse`, `redis-langfuse` and MinIO bucket `langfuse-events` (ADR-0019) | 3030 (UI + API); worker and stores have no host port |
| jaeger (profile `observability`) | `jaegertracing/all-in-one:1.57` | 16686 |
| prometheus (profile `observability`) | `prom/prometheus:v2.55.1` | 9090 |
| grafana (profile `observability`) | `grafana/grafana:11.0.0` | 3003; anonymous access and sign-up off; datasources `prometheus` and `EvalDB` (uid `eval-db`, role `eval_ro` on `eval_db`, password from `GRAFANA_EVAL_DB_PASSWORD`, default `eval_ro_local`); folder "LLM eval" provisioned read-only from `infra/observability/grafana/provisioning/dashboards/llm-eval/` (six dashboards) |
| otel-collector (profile `observability`) | `otel/opentelemetry-collector-contrib:0.104.0` | 4317 (OTLP gRPC), 4318 (OTLP HTTP), 8889 (metrics) |
| loki (profile `observability`) | `grafana/loki:3.7.0` | none; logs of the last 24 hours, read through the Grafana data source `Loki` |
| alloy (profile `observability`) | `grafana/alloy:v1.12.0` | none; reads the container logs of this compose project from the Docker socket (`DOCKER_GID` = its group on Linux, default 0) |

The compose comment ties the Qdrant pin to the `qdrant-client` 1.19 used by consumers;
bump them together. There is no `.env.example` and no drift gate here.

## Run locally

The whole stack, from the repository root:

```bash
docker compose up -d --build                                       # infra + every service
OTEL_ENABLED=true docker compose --profile observability up -d   # plus Grafana, Prometheus, Jaeger, Loki, Kafka UI, OTel collector
docker compose --profile jobs run --rm recsys
```

The spans and metrics of `ai` are off on their own. To see `gateway` and `ai` in one Jaeger trace, also set
`AI_OTEL_EXPORTER_OTLP_ENDPOINT=http://otel-collector:4318` (OTLP over HTTP, not 4317).

Infra only, from the repository root:

```bash
docker compose up -d postgres redis qdrant redpanda opensearch minio
docker compose --profile '*' down      # keep volumes
docker compose --profile '*' down -v   # DESTROYS all local data
```

The network is `agora_default`.

## Dashboards

The CI runs `infra/observability/check_dashboards.py`: Grafana dashboard and datasource rules (known datasource uids, `eval_dash` views only with `$__timeFilter`, no identity columns, ranges, refresh, `eval-db` limits and password reference). Unit tests: `cd infra/observability && python3 -m pytest tests -q`.
