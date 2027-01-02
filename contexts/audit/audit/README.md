# audit

Go gRPC service that owns the **append-only audit trail** bounded context: who (`actor_id`) did what (`action`) to which target (`target_type` + `target_id`), with free-form string metadata. It is a deployed service (compose: `audit`, gRPC `:50066`, no host port published) with its own Postgres database `audit_db` (Rule 3, database per service). It has no upstream dependencies, publishes no events and consumes `UserErased` only (see Events). The gateway forwards only `QueryAuditLog`; `WriteAuditEvent` answers `unimplemented` (HTTP 501) at the edge (`edge/gateway/internal/edge/audit.go`, `UPSTREAM_AUDIT_ADDR=audit:50066`).

Go 1.26, package `github.com/buidangphuc/agora/contexts/audit/audit` of the root module (`go.mod` at the repository root, ADR-0023). The image is built by `infra/docker/go.Dockerfile` with `UNIT=contexts/audit/audit`.

## Contract

Served from `contracts/platform/audit/v1/audit.proto`: `platform.audit.v1.AuditService`. The principal comes from gateway-forwarded metadata `x-principal-id`, `x-principal-type`, `x-principal-scopes` (auth via `grpcx`). The `grpcx` auth interceptor only populates the principal; each handler authorizes as its first statement. `RequirePrincipal` rejects a missing, `anonymous` or ANONYMOUS-type principal with `Unauthenticated`.

| RPC | Authorization and behaviour |
|---|---|
| `WriteAuditEvent` | Service-only: requires a `service` principal holding `audit.write` (`Unauthenticated` with no/anonymous principal, `PermissionDenied` for users incl. admins and scopeless services). The stored `actor_id` is the request's `actor_id` if set, else the service's own id. An `action` or `target_type` outside the catalogue (`packages/go/pkg/auditx`, the same lists as `contracts/testdata/audit-catalogue.json`), an empty one included, returns `InvalidArgument`. The response is empty (fire-and-forget); the server assigns `id` (`audit_` + the full 36-character UUID, 42 characters, fits `VARCHAR(64)`; rows stored with the older `audit_` + 8 hex ids stay unchanged) and `created_at`. Storage failures return a generic `Internal` ("internal error"); the cause is logged server-side. |
| `QueryAuditLog` | Authenticated, then a user with the permission `audit.view` (`PermissionDenied` otherwise, service principals included). Optional filters, combined with AND: `actor_id`, `target_type`, `target_id`, `action` (all exact match; absent or empty means no filter) and a `created_at` range (`created_after` inclusive, `created_before` exclusive; `created_after` later than `created_before` returns `InvalidArgument`, equal bounds match nothing). Newest first (`created_at DESC, id DESC`). The page cursor is a row offset as a decimal string; an empty or malformed cursor means the first page. `page_size` defaults to 20 and is capped at 100 (`internal/audit`). `next_cursor` is set only while more rows remain; `total` is the match count before paging. |

Also served: gRPC health (see Configuration) and server reflection (only when `GRPC_REFLECTION_ENABLED=true`, accepted only when `ENV` is local or test).

Consumes: nothing (no upstream RPCs).

## Events

| Direction | Topic | Type | Notes |
|---|---|---|---|
| Consumes | `identity.events` | `platform.identity.v1.UserErased` (others ignored) | Group `audit.erasure`; poison records go to `identity.events.audit.dlq`. Sets the typed-text key of the events about the user to the empty string (`EraseNotes` in `internal/store`): `note` of `user.set_status` and `listing.moderate`, `reason` of `review.hide` and `review.unhide`, `resolution` of `dispute.resolve`, `resolution_note` of `report.resolve`, `note` of `referral.reward_resolve`. Producers of the last five name the accounts in `about_user_ids` (comma separated). `report.resolve` also names the reporter in `erasure_reporter_id`: for that user the note is emptied and the key removed. No answer of `QueryAuditLog` holds the key, and it is removed from events older than `REPORT_RETENTION_DAYS`. A new action with typed text needs its line there. |

## Data

Database `audit_db` (role `audit_app`, which reads and writes rows only) on the stack's shared Postgres. One table, `audit_events`, from `contexts/audit/migrations/audit/0001_init.up.sql`:

| Column | Type |
|---|---|
| `id` | `VARCHAR(64)` primary key |
| `actor_id` | `VARCHAR(64)` not null, default `''` |
| `action` | `VARCHAR(128)` not null |
| `target_type`, `target_id` | `VARCHAR(64)` not null, default `''` |
| `metadata` | `JSONB` not null, default `{}` |
| `created_at` | `TIMESTAMPTZ` not null, default `NOW()` (the service writes `NOW()`) |

Indexes: `(actor_id, created_at DESC)`, `(target_type, target_id, created_at DESC)` and `(action, created_at DESC)`. Rows are immutable but for the erasure of typed text about an erased account and the removal of `erasure_reporter_id` (see Events): the code issues no other `UPDATE` and no `DELETE`, and there is no such RPC.

The service holds no migration. The SQL is in `contexts/audit/migrations/audit`; the image `agora-audit-migrations` (`infra/docker/migrations.Dockerfile`) applies it as the role `audit_owner`, and exits non-zero on failure or a dirty state. `app.Run` never migrates and fails boot when Postgres is unreachable.

## Configuration

Loaded by the `packages/go` config (`internal/config/config.go`): `GRPC_PORT` (required; compose and the chart set `50066`), `GRPC_HOST`, `SHUTDOWN_GRACE`, `SHUTDOWN_DRAIN_DELAY`, `GRPC_REFLECTION_ENABLED` (default `false`), `KAFKA_BROKERS` (required), `IDENTITY_EVENTS_TOPIC` (default `identity.events`), `AUDIT_ERASURE_CONSUMER_GROUP` (default `audit.erasure`), `AUDIT_ERASURE_DLQ_TOPIC` (default `identity.events.audit.dlq`), `REPORT_RETENTION_DAYS` (default `730`, the same value as `engagement`), `REPORT_SWEEP_INTERVAL` (default `24h`), `DATABASE_URL` (required), `DB_MAX_CONNS` (default `10`), `ENV` (required) and the `LOG_*` and `OTEL_*` groups. Health is served as `""` (readiness, follows Postgres) and `liveness`; shutdown drains health first.

## Run locally

From the repo root (Postgres and the `agora_default` network come from the shared stack):

```bash
docker compose up -d --build audit      # runs audit-migrate first
```

or the whole stack with `docker compose up -d --build`. Standalone, against a migrated Postgres:

```bash
make proto   # writes packages/go/gen; once, and after a proto change
DATABASE_URL=postgres://... make run UNIT=contexts/audit/audit          # go run ./cmd/server
```

Call `QueryAuditLog` through the gateway (`POST /platform.audit.v1.AuditService/QueryAuditLog`), or call either RPC directly with a gRPC client that sets the `x-principal-*` metadata; reflection is available when `GRPC_REFLECTION_ENABLED=true`.

## Build, test and lint

```bash
make proto   # writes packages/go/gen; once, and after a proto change
make build UNIT=contexts/audit/audit      # go build ./...
make test UNIT=contexts/audit/audit       # go test -race ./...
make check UNIT=contexts/audit/audit      # go vet, golangci-lint, tests, .env.example check
make tidy       # go mod tidy
```

`make check` runs the checks of this unit with real stores; the CI runs them without. Store and app tests run against a Postgres testcontainer; `make check` sets `GO_SDK_REQUIRE_DOCKER=1`, so they fail instead of skipping when Docker is missing.

## Spec and verification

- `FEATURES.yaml` lists the audit features; each is `not-testable` and names the lower tests that prove it.
- Verify from the repo root: `make -C e2e features-check` and `make -C e2e spec-check CHANGE=<id>` (every scenario of an OpenSpec change is green).
- Changes go through OpenSpec (`openspec/changes/<id>` at the repo root): propose, implement code and e2e together, verify, archive. See the root `README.md` (ASDLC).

## Gotchas

- The stubs in `packages/go/gen` are shared by every Go unit and gitignored. Run `make proto` after a clone and after a proto change;
  the build, the tests and the image build fail without them. Never hand-edit them.
- The contract is `contracts` (ADR-0021). Change it there and regenerate; `contracts/buf.gen.yaml` covers every package.
- Pagination is an offset, newest first, so rows written between two pages can appear on both. None is skipped.
- A caller that retries after a lost answer can write the same action twice; a reader sees two rows.
- Principal metadata is trusted as forwarded; the service is meant to be reachable only through the gateway or from other services.
- `coverage.out` and `coverage.summary` are gitignored test artifacts.

## Known gaps

- `.env.example:12` points `DATABASE_URL` at `localhost:5447`, but the shared compose Postgres publishes `5432` (`infra/compose/infra.yaml`). Change the port for a standalone run against it.

## Links

- Rules and recipe: root `AGENTS.md`.
- ADRs in `docs/adr/`: 0021 proto source, 0023 Go module and image, 0003 / 0006 / 0010 auth and zero trust.
