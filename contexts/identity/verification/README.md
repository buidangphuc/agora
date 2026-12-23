# team-verification

Seller/user KYC verification service (Go, gRPC), built on `packages/go` at a tagged release, currently `v1.2.0` (ADR-0016). Bounded context: **verification**. It
owns the `verification_db` database (database-per-service) and the
`platform.verification.v1.VerificationService` gRPC API on port **50064**: users submit a
document *reference*, an admin approves or rejects it, and anyone authorized can read the
resulting status and verified-badge flag.

Status: deployed in the root compose stack. Only an opaque `doc_ref` string (storage key) is
stored, never real document bytes. The service always uses Postgres; there is no memory mode.

Layout: `cmd/server` (config load, `migrate up` subcommand) -> `internal/app` (wiring: logx, otelx, healthx, mockdata, postgres, auditx, grpcx, lifecycle) -> `internal/rpc` -> `internal/verification` -> `internal/store`; `internal/upstream` adapts `audit` to `auditx.Writer`.

## Contract

Served: `platform.verification.v1.VerificationService` (contract in `platform-core/packages/proto/platform/verification/v1/`).
Identity comes from gateway-forwarded metadata (`x-principal-id`, `x-principal-type`,
`x-principal-scopes`, ADR-0003); the service does no JWT handling. The caller is
`team-gateway` (`UPSTREAM_VERIFICATION_ADDR`, default `team-verification-svc:50064`).

| RPC | Request -> response | Authorization | Errors |
|---|---|---|---|
| `SubmitKyc` | `doc_type`, `doc_ref`, `additional_doc_refs` (1..3 keys from `CreateKycUploadUrl`) -> `id`, `status` (`PENDING`) | USER principal. Owner is the principal id, never the body. Each key must be the caller's unused grant with an uploaded object matching its type and size; earlier submissions get `superseded_at`. | `Unauthenticated` (none/anonymous), `PermissionDenied` (service principal), `InvalidArgument` (blank `doc_type`/`doc_ref`, more than 3 docs, unknown/foreign/used key), `FailedPrecondition` (expired grant, object missing or mismatching) |
| `GetVerificationStatus` | `user_id` -> `status`, `badge`, `reject_reason_code` | Empty or own `user_id`: USER principal only. Any other `user_id`: `admin` scope, or a service principal with `verification.read` (no `reject_reason_code`). | `Unauthenticated`, `PermissionDenied` |
| `CreateKycUploadUrl` | `content_type`, `size_bytes` -> presigned PUT `upload_url`, `doc_ref` | USER principal; at most 3 open grants | `Unauthenticated`, `PermissionDenied`, `InvalidArgument`, `ResourceExhausted` |
| `ListKycSubmissions` | `status`, cursor, page size -> submissions (oldest first) | `admin` scope | `PermissionDenied`, `InvalidArgument` |
| `GetKycDocumentUrl` | `submission_id`, `index` -> presigned GET (5 min) | `admin` scope; audited before the URL is issued | `PermissionDenied`, `NotFound`, `InvalidArgument`, `Unavailable` |
| `GetPublicBadges` | 1..50 `user_ids` -> badges | Any caller, including anonymous | `InvalidArgument` |
| `ReviewKyc` | `id`, `decision`, `reason_code` -> `status` | `admin` scope, and a reviewer cannot review their own submission. | `Unauthenticated`, `PermissionDenied` (missing scope / own submission), `InvalidArgument` (empty id, bad decision, `reason_code` missing on reject or set on approve), `NotFound`, `FailedPrecondition` (already reviewed) |

Behavior notes:

- `decision` accepts (case-insensitive) `approve|approved|verify|verified` -> `VERIFIED` and
  `reject|rejected|deny|denied` -> `REJECTED`.
- A review is final: only a `PENDING` submission can be updated (guarded in the SQL `UPDATE`).
- `badge` is `status == VERIFIED`. A user with no submission is reported as `NOT_SUBMITTED`, no badge.
- `reason_code` is lower_snake_case, at most 64 characters, required on reject and empty on approve.
- Upload grants: `image/jpeg`, `image/png` or `application/pdf`, 1..5242880 bytes, valid 15 minutes.
- Status is that of the user's latest submission (by `created_at`).
- gRPC health (`grpc.health.v1`) is always enabled: the overall status is readiness (follows the database), the `liveness` service does not depend on the database. Server reflection is off unless `GRPC_REFLECTION_ENABLED=true` in a local or test `ENV`.

Consumes: `audit` (`WriteAuditEvent`, service principal `service-team-verification` with scope
`audit.write`, single attempt bounded to 2 s by `auditx.Gate`).

`ReviewKyc` writes a `kyc.review` audit event (target `kyc_submission`, metadata `decision` and
`user_id`) after validation and before the decision is applied. It fails closed: any audit error,
returns `Unavailable` ("audit trail unavailable") and leaves the submission `PENDING`. `UPSTREAM_AUDIT_ADDR` is required in every ENV: boot fails without it.
Submit and status do not depend on `audit`.

## Events

Consumes `identity.events` (group `team-verification-identity`): `UserErased` deletes the user's
KYC objects first, then their submissions, documents and upload grants in one transaction. A
storage outage returns a retryable error; a malformed event is permanent. Dead letters go to
`identity.events.team-verification.dlq`. Other event types are ignored. Publishes nothing.

A retention sweeper runs hourly: documents of a `REJECTED` submission 90 days after review, and of
a superseded submission 90 days after `superseded_at`, are deleted from storage first and then marked
`deleted_at`; a failed object delete is retried on the next run. The same tick also sweeps abandoned upload grants: rows with `used_at IS NULL` and `expires_at` more than 1 hour in the past (`abandonedMargin`) are listed in key-ordered batches, the object is deleted first (an absent object counts as deleted), then the row, only while `used_at IS NULL`, so a submission racing the sweep keeps its grant. A failed object delete keeps the row for the next tick and never stops the batch.

## Data

Database `verification_db` (role `verification_svc`), table `kyc_submissions`:
`id`, `user_id`, `doc_type`, `doc_ref`, `status` (`PENDING|VERIFIED|REJECTED`, CHECK),
`reviewed_at`, `created_at`, `reason_code`, `superseded_at`; plus `kyc_upload_grants` and
`kyc_documents`. A user may have many submissions. Index
`idx_kyc_submissions_user_id (user_id, created_at DESC)` serves the latest-submission lookup.

One initial migration: `internal/store/migrations/0001_init.{up,down}.sql` (golang-migrate). In compose
it runs via the one-shot `team-verification-migrate` job, which the service depends on.
The binary embeds it: `server migrate up` (reads `DATABASE_URL`) applies it and exits. `app.Run` never migrates.

## Configuration

`internal/config.Settings` is composed of the go-sdk config groups (`Runtime`, `GRPC`, `Postgres`, `OTel`, `MockData`) plus `UPSTREAM_AUDIT_ADDR`, loaded with `sdkconfig.Load`. `.env.example` lists these variables.

| Var | Default | Meaning |
|---|---|---|
| `ENV` | none | Required. `local`, `test`, `staging` or `prod`; strict environments refuse unsafe options |
| `LOG_LEVEL` | `info` | Log level |
| `LOG_JSON` | `true` | JSON log output |
| `GRPC_HOST` | `0.0.0.0` | gRPC bind host |
| `GRPC_PORT` | none | Required. gRPC listen port (`50064` in the Dockerfile and compose) |
| `GRPC_REFLECTION_ENABLED` | `false` | gRPC reflection; only allowed when `ENV` is local or test |
| `SHUTDOWN_GRACE` | `10s` | Graceful shutdown timeout |
| `SHUTDOWN_DRAIN_DELAY` | `0s` | Delay between NOT_SERVING and stop |
| `DATABASE_URL` | none | Required. Postgres DSN; an unreachable database fails boot |
| `DB_MAX_CONNS` | `10` | Postgres pool size |
| `UPSTREAM_AUDIT_ADDR` | none | Required. `audit` gRPC address |
| `MOCK_DATA` | empty | Mock-data adapters; the service has none, so any value fails boot (refused in strict ENV) |
| `STORAGE_ENDPOINT`, `STORAGE_BUCKET`, `STORAGE_ACCESS_KEY`, `STORAGE_SECRET_KEY` | none | Required. MinIO bucket holding KYC documents |
| `STORAGE_REGION`, `STORAGE_USE_SSL` | `us-east-1`, `false` | Storage region and TLS |
| `STORAGE_PUBLIC_ENDPOINT` | empty (= `STORAGE_ENDPOINT`) | Host the presigned upload and download URLs are signed for, reachable from the browser |
| `KAFKA_BROKERS` | none | Kafka brokers (go-sdk `Kafka` group) |
| `KAFKA_IDENTITY_TOPIC` | `identity.events` | UserErased source topic |
| `KAFKA_IDENTITY_DLQ_TOPIC` | `identity.events.team-verification.dlq` | Dead-letter topic |
| `KAFKA_IDENTITY_GROUP` | `team-verification-identity` | Consumer group |
| `OTEL_ENABLED` | `false` | Enable OpenTelemetry export |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `localhost:4317` | OTLP endpoint |
| `OTEL_SERVICE_NAME` | `team-verification` | OTel service name |

## Run locally

Root compose (from the repo root):

```bash
docker compose up team-verification
```

This starts Postgres, runs `team-verification-migrate`, then `team-verification-svc` on
`:50064`. It is not a `jobs`-profile service.

Standalone (needs a migrated Postgres, e.g. the compose one):

```bash
make proto UNIT=contexts/identity/verification   # first, see Gotchas
make migrate UNIT=contexts/identity/verification   # needs DATABASE_URL
make run UNIT=contexts/identity/verification     # go run ./cmd/server
```

## Build, test, lint

| Command | Does |
|---|---|
| `make proto UNIT=contexts/identity/verification` | `buf generate` into `generated/` |
| `make build UNIT=contexts/identity/verification` | `go build ./...` |
| `make check UNIT=contexts/identity/verification` | Local gate from the root `Makefile` (vet, lint, tests, `.env.example` check) |
| `make test UNIT=contexts/identity/verification` | `go test ./...` (store and app tests use Docker Postgres via testkit) |
| `make tidy UNIT=contexts/identity/verification` | `go mod tidy` |

Lint config comes from the go-sdk `.golangci.yml`.

## Spec and verification

- `FEATURES.yaml` (repo root) has 126 features: 15 `automated` (self-approval, approval, rejection, KYC documents and audit
  scenarios) and 111 `not-testable` unit-level entries.
- E2E coverage: `platform-e2e/tests/e2e/features/services/verification_access.feature` and
  `services/verification_kyc_audit.feature`.
  Verify with `make -C platform-e2e features-check`, and for a change
  `make -C platform-e2e spec-check CHANGE=<id>`.
- Changes go through OpenSpec (`openspec/changes/<id>`) per the root README's ASDLC.

## Gotchas

- `generated/` is gitignored. Run `make proto UNIT=contexts/identity/verification` after cloning and after any proto change.
  `buf.gen.yaml` uses remote buf.build plugins, so it needs network access.
- The contract is `platform-core/packages/proto` (ADR-0021). Change it there and regenerate. A package this unit starts to use
  also goes in the `paths` of `buf.gen.yaml`.
- Without gateway-forwarded principal metadata every RPC returns `Unauthenticated`.

## Known gaps

- Principal metadata is trusted as-is, so the service must only be reachable from the gateway
  (network-level zero trust, ADR-0010).
- No `.github` CI in this repo.
- `docker-compose.services.yaml` sets `IDENTITY_EVENTS_TOPIC` for team-verification, but the
  service reads `KAFKA_IDENTITY_TOPIC` (`internal/config/config.go`); it works only because the
  default is `identity.events`.

## Links

- Root rules: [`../../../AGENTS.md`](../../../AGENTS.md)
- ADRs: [`0003-auth-model`](../../../platform-core/docs/ADR/0003-auth-model.md),
  [`0010-service-zero-trust`](../../../platform-core/docs/ADR/0010-service-zero-trust.md),
  [`0001-proto-distribution`](../../../platform-core/docs/ADR/0001-proto-distribution.md)
