# verification

Seller/user KYC verification service (Go, gRPC), built on `packages/go` in the root module (ADR-0016, ADR-0023). Bounded context: **verification**. It
owns the `verification_db` database (database-per-service) and the
`platform.verification.v1.VerificationService` gRPC API on port **50064**: users submit a
document *reference*, staff approve or reject it, and anyone authorized can read the
resulting status and verified-badge flag.

Status: deployed in the root compose stack. The database holds only object
keys (`doc_ref`); the document bytes are in the MinIO bucket `STORAGE_BUCKET`. The service always uses Postgres; there is no memory mode.

Layout: `cmd/server` (config load) -> `internal/app` (wiring: logx, otelx, healthx, mockdata, postgres, auditx, kafkax, consume, grpcx, lifecycle) -> `internal/rpc` -> `internal/verification` -> `internal/store`; `internal/upstream` adapts `audit` to `auditx.Writer`, `internal/objects` is the MinIO client, `internal/events` the `UserErased` consumer and `internal/retention` the sweeper.

## Contract

Served: `platform.verification.v1.VerificationService` (contract in `contracts/platform/verification/v1/`).
Identity comes from gateway-forwarded metadata (`x-principal-id`, `x-principal-type`,
`x-principal-scopes`, ADR-0003); the service does no JWT handling. The callers are
`gateway` (`UPSTREAM_VERIFICATION_ADDR`, default `verification:50064`) and `payment`, which calls
`GetVerificationStatus` as `service-payment` with `verification.read` before a payout.

| RPC | Request -> response | Authorization | Errors |
|---|---|---|---|
| `SubmitKyc` | `document_type` (`NATIONAL_ID`, `PASSPORT`, `BUSINESS_LICENSE`), `doc_ref`, `additional_doc_refs` (1..3 keys from `CreateKycUploadUrl`) -> `id`, `status` (`PENDING`) | USER principal. Owner is the principal id, never the body. Each key must be the caller's unused grant with an uploaded object matching its type and size; earlier submissions get `superseded_at`; submissions of one user commit one after another. | `Unauthenticated` (none/anonymous), `PermissionDenied` (service principal), `InvalidArgument` (unknown or missing `document_type`, blank `doc_ref`, more than 3 docs, unknown/foreign/used key), `FailedPrecondition` (expired grant, object missing or mismatching) |
| `GetVerificationStatus` | `user_id` -> `status`, `badge`, `reject_reason` | Empty or own `user_id`: USER principal only. Any other `user_id`: a user with the staff permission `kyc.view`, or a service principal with `verification.read` (no `reject_reason`). | `Unauthenticated`, `PermissionDenied` |
| `CreateKycUploadUrl` | `content_type`, `size_bytes` -> presigned PUT `upload_url`, `doc_ref`, `expires_at` | USER principal; at most 10 open grants (`maxOpenGrants`) | `Unauthenticated`, `PermissionDenied`, `InvalidArgument`, `ResourceExhausted` |
| `ListKycSubmissions` | `status`, cursor, page size -> submissions (oldest first) | User with the staff permission `kyc.view` | `Unauthenticated`, `PermissionDenied`, `InvalidArgument` |
| `GetKycDocumentUrl` | `submission_id`, `index` -> presigned GET (5 min) | User with the staff permission `kyc.open_document`; audited before the URL is issued | `Unauthenticated`, `PermissionDenied`, `NotFound`, `InvalidArgument`, `Unavailable`, `FailedPrecondition` with reason `DOCUMENT_CHANGED` |
| `GetPublicBadges` | 1..50 `user_ids` -> badges | Any caller, including anonymous | `InvalidArgument` |
| `ReviewKyc` | `id`, `review_decision`, `reject_reason` -> `status` | User with the staff permission `kyc.decide`, and a reviewer cannot review their own submission. | `Unauthenticated`, `PermissionDenied` (missing scope / own submission), `InvalidArgument` (empty id, unset or unknown `review_decision`, `reject_reason` missing or unknown on reject, or set on approve), `NotFound`, `FailedPrecondition` (already reviewed; on approve also reason `DOCUMENT_CHANGED`) |

A refusal for a state or a limit carries an `ErrorInfo` of the domain `verification`, one reason per cause, with `limit` as metadata for the size, the document count and the open grants. The list is `contracts/testdata/refusal-reasons.json`.

Behavior notes:

- `review_decision` `APPROVE` -> `VERIFIED` and `REJECT` -> `REJECTED`; the text `decision` is not read.
- A stored status that the service does not know is `INTERNAL`.
- A review is final: only a `PENDING` submission can be updated (guarded in the SQL `UPDATE`).
- A submission stores the ETag of each document. Opening a document and approving read the ETag from the storage again: a missing
  object or another ETag answers `DOCUMENT_CHANGED` (`ErrorInfo`, domain `verification`). An approval checks all documents before the
  audit event and again before the update, and fails when the storage does not answer. A rejection does not read the storage.
- `badge` is `status == VERIFIED`. A user with no submission is reported as `NOT_SUBMITTED`, no badge.
- `reject_reason` is an enum value (`KycRejectReason`), required on reject and unset on approve. The table and the audit entry keep its lower-case name (`document_expired`) as `reason_code`; the text fields `doc_type`, `reason_code` and `reject_reason_code` of the contract are never read or set.
- Upload grants: `image/jpeg`, `image/png` or `application/pdf`, 1..5242880 bytes, valid 15 minutes.
- Status is that of the user's latest submission (by `created_at`).
- gRPC health (`grpc.health.v1`) is always enabled: the overall status is readiness (follows the database), the `liveness` service does not depend on the database. Server reflection is off unless `GRPC_REFLECTION_ENABLED=true` in a local or test `ENV`.

Consumes: `audit` (`WriteAuditEvent`, service principal `service-verification` with scope
`audit.write`, single attempt bounded to 2 s by `auditx.Gate`).

`ReviewKyc` writes a `kyc.review` audit event (target `kyc_submission`, metadata `decision`,
`user_id` and `reason_code`) after validation and before the decision is applied. It fails closed: any audit error
returns `Unavailable` ("audit trail unavailable") and leaves the submission `PENDING`. `UPSTREAM_AUDIT_ADDR` is required in every ENV: boot fails without it.
`GetKycDocumentUrl` writes `kyc.document_view` (same target, metadata `user_id` and `index`) the same way
before it issues the URL. Submit and status do not depend on `audit`.

## Events

Consumes `identity.events` (group `verification.identity`): `UserErased` deletes the user's
KYC objects first, then their submissions and documents in one transaction. The upload grants lose their
owner and count as unused, so the abandoned-grant sweep below also deletes an object uploaded later through
a URL that was still valid. A
storage outage returns a retryable error; a malformed event is permanent. Dead letters go to
`identity.events.verification.dlq`. Other event types are ignored. Publishes nothing.

A retention sweeper runs hourly: documents of a `REJECTED` submission 90 days after review, and of
a superseded submission 90 days after `superseded_at`, are deleted from storage first and then marked
`deleted_at`; a failed object delete is retried on the next run. The same tick also sweeps abandoned upload grants: rows with `used_at IS NULL` and `expires_at` more than 1 hour in the past (`abandonedMargin`) are listed in key-ordered batches, the object is deleted first (an absent object counts as deleted), then the row, only while `used_at IS NULL`, so a submission racing the sweep keeps its grant. A failed object delete keeps the row for the next tick and never stops the batch.

## Data

Database `verification_db` (role `verification_app`, which reads and writes rows only), table `kyc_submissions`:
`id`, `user_id`, `doc_type` (CHECK), `doc_ref`, `status` (`PENDING|VERIFIED|REJECTED`, CHECK),
`reviewed_at`, `created_at`, `reason_code` (CHECK), `superseded_at`; plus `kyc_upload_grants` and
`kyc_documents` (one row per document with its object key, type, size and `etag`). A user may have many submissions. Index
`idx_kyc_submissions_user_id (user_id, created_at DESC)` serves the latest-submission lookup.

The service holds no migration. The migration `0001_init` in `contexts/identity/migrations/verification` (golang-migrate) creates the schema;
the image `agora-identity-migrations` (`infra/docker/migrations.Dockerfile`, argument `verification`) applies it as the role `verification_owner`, and exits
non-zero on failure or a dirty state. In compose the one-shot `verification-migrate` job does this before the service starts. `app.Run` never migrates.

## Configuration

`internal/config.Settings` is composed of the `packages/go` config groups (`Runtime`, `Postgres`, `OTel`, `MockData`, `Kafka`) plus its own `Listener` (the `GRPC_*` and `SHUTDOWN_*` keys), `Audit`, `Storage` and `Events` groups, loaded with `sdkconfig.Load`. `.env.example` lists these variables.

| Var | Default | Meaning |
|---|---|---|
| `ENV` | none | Required. `local`, `test`, `staging` or `prod`; strict environments refuse unsafe options |
| `LOG_LEVEL` | `info` | Log level |
| `LOG_JSON` | `true` | JSON log output |
| `GRPC_HOST` | empty (all interfaces) | gRPC bind host (`.env.example` sets `0.0.0.0`) |
| `GRPC_PORT` | none | Required. gRPC listen port (`50064` in compose and the chart) |
| `GRPC_REFLECTION_ENABLED` | `false` | gRPC reflection; only allowed when `ENV` is local or test |
| `SHUTDOWN_GRACE` | `10s` | Time running calls get to finish; the workers and the closers get up to 2 s each after it. |
| `SHUTDOWN_DRAIN_DELAY` | `0s` | Delay between NOT_SERVING and stop |
| `DATABASE_URL` | none | Required. Postgres DSN; an unreachable database fails boot |
| `DB_MAX_CONNS` | `10` | Postgres pool size |
| `UPSTREAM_AUDIT_ADDR` | none | Required. `audit` gRPC address |
| `MOCK_DATA` | empty | Mock-data adapters; the service has none, so any value fails boot (refused in strict ENV) |
| `STORAGE_ENDPOINT`, `STORAGE_BUCKET`, `STORAGE_ACCESS_KEY`, `STORAGE_SECRET_KEY` | none | Required. MinIO bucket holding KYC documents. The `minioadmin` keys are refused when `ENV` is staging or prod |
| `STORAGE_REGION`, `STORAGE_USE_SSL` | `us-east-1`, `false` | Storage region and TLS |
| `STORAGE_PUBLIC_ENDPOINT` | empty (= `STORAGE_ENDPOINT`) | Host the presigned upload and download URLs are signed for, reachable from the browser |
| `KAFKA_BROKERS` | `localhost:9092` when `ENV` is local or test | Kafka brokers; required when `ENV` is staging or prod |
| `KAFKA_IDENTITY_TOPIC` | `identity.events` | UserErased source topic |
| `KAFKA_IDENTITY_DLQ_TOPIC` | `identity.events.verification.dlq` | Dead-letter topic |
| `KAFKA_IDENTITY_GROUP` | `verification.identity` | Consumer group |
| `OTEL_ENABLED` | `false` | Enable OpenTelemetry export |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty | OTLP endpoint (`.env.example` sets `localhost:4317`) |
| `OTEL_SERVICE_NAME` | `verification` | OTel service name |

## Run locally

Root compose (from the repo root):

```bash
docker compose up verification
```

This starts Postgres, MinIO and Redpanda, runs `verification-migrate`, `kyc-minio-init` (creates the private bucket)
and `redpanda-init`, then `verification` on `:50064` (compose network only, no host port). It is not a
`jobs`-profile service.

Standalone (needs a migrated Postgres, e.g. the compose one):

```bash
make proto   # writes packages/go/gen; once, and after a proto change
make migrate UNIT=contexts/identity/verification   # with DATABASE_URL of the login verification_migrator
make run UNIT=contexts/identity/verification     # go run ./cmd/server
```

## Build, test, lint

| Command | Does |
|---|---|
| `make proto` | `buf generate` of the whole contract into `packages/go/gen` (needs `buf`, and network for the remote plugins) |
| `make build UNIT=contexts/identity/verification` | `go build ./...` |
| `make check UNIT=contexts/identity/verification` | Local gate from the root `Makefile` (vet, lint, tests, `.env.example` check) |
| `make test UNIT=contexts/identity/verification` | `go test -race ./...` (store and app tests use Docker Postgres via testkit) |
| `make tidy` | `go mod tidy` in the root module |

Lint config comes from `packages/go/.golangci.yml`.

## Spec and verification

- `FEATURES.yaml` (in this directory) has 142 features: 1 `automated` (the audited document view) and 141 `not-testable` entries.
- E2E coverage: `e2e/tests/e2e/features/admin/kyc_queue.feature`.
  Verify with `make -C e2e features-check`, and for a change
  `make -C e2e spec-check CHANGE=<id>`.
- Changes go through OpenSpec (`openspec/changes/<id>`) per the root README's ASDLC.

## Gotchas

- The stubs in `packages/go/gen` are shared by every Go unit and gitignored. Run `make proto` after a clone and after a proto change;
  the build, the tests and the image build fail without them. Never hand-edit them.
- The contract is `contracts` (ADR-0021). Change it there and regenerate; `contracts/buf.gen.yaml` covers every package.
- Without gateway-forwarded principal metadata every RPC except `GetPublicBadges` returns `Unauthenticated`.

## Known gaps

- Principal metadata is trusted as-is, so the service must only be reachable from the gateway
  (network-level zero trust, ADR-0010).
- `.env.example:12` points `DATABASE_URL` at `localhost:5444` and `.env.example:24` points `KAFKA_BROKERS` at
  `localhost:9092`, but the compose Postgres publishes `5432` and Redpanda publishes `19092`
  (`infra/compose/infra.yaml`). Change both for a standalone run against them.

## Links

- Root rules: [`../../../AGENTS.md`](../../../AGENTS.md)
- ADRs: [`0003-auth-model`](../../../docs/adr/0003-auth-model.md),
  [`0010-service-zero-trust`](../../../docs/adr/0010-service-zero-trust.md),
  [`0001-proto-distribution`](../../../docs/adr/0001-proto-distribution.md)
