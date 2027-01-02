# chat

Go gRPC service for the **Chat** bounded context: 1:1 buyer-to-seller conversation threads tied
to a listing, messages (text, listing card, quick reply), per-party unread counters,
participant-scoped message search, and built-in quick replies. It also produces the
`chat.events` Kafka stream (one `ChatMessage` event per stored message) through a transactional
outbox. It owns the `chat_db` database and serves `platform.chat.v1.ChatService` on `:50057`.

Status: deployed service, wired in the root `infra/compose/services.yaml`.

## 1. Contract

Proto: `contracts/platform/chat/v1/chat.proto`.
Every implemented RPC calls `auth.RequirePrincipal` (`packages/go/pkg/auth`), which rejects a missing, empty or
`anonymous`/ANONYMOUS principal with `Unauthenticated`. The principal comes from the gateway's
`x-principal-id`, `x-principal-type` and `x-principal-scopes` metadata, which the
interceptor chain of `grpcx.NewServer` parses; no scopes are checked.

| RPC | Authorization rule |
|---|---|
| `GetOrCreateThread` | Any authenticated user; the caller becomes `buyer_id`. `seller_id` and `listing_id` are required and `seller_id` must differ from the caller (`InvalidArgument`). `seller_id` must equal the owner `listing` reports for the listing (`InvalidArgument` otherwise, without ids in the message); an unknown or invisible listing is `NotFound`, an unreachable `listing` is `Unavailable`. Checks run in that order, before any store access. Unique on `(buyer_id, seller_id, listing_id)`. A new thread stores the title and the first image key of the same `GetListing` response; a later change of the listing does not change it. |
| `ListThreads` | Any authenticated user; returns only threads where the caller is buyer or seller. |
| `GetThreadMessages` | Caller must be the thread's buyer or seller (`PermissionDenied` otherwise, `NotFound` if no thread). Page 1 holds the newest messages, the next page the messages before them; inside a page the order is oldest first. Ordered by `created_at`, then `id`. |
| `SendMessage` | Same participant check, then `content` is capped at 4000 runes (`InvalidArgument` `content too long`); the type must be one of the three in the contract, a `LISTING_CARD` needs `listing_id`, and a non-empty `payload` is refused, because no client sends one (`InvalidArgument` otherwise). The rules a user can hit send an ErrorInfo reason. Persists the message, updates the thread and enqueues the event. Rich kinds (`MESSAGE_TYPE_LISTING_CARD`, `MESSAGE_TYPE_QUICK_REPLY`) use this same RPC. |
| `MarkThreadRead` | Same participant check. Resets only the caller's unread counter. |
| `SearchMessages` | Any authenticated user; case-insensitive search for the literal text, limited to threads the caller participates in. A blank query returns an empty result. |
| `ListQuickReplies` | Any authenticated user. Returns the codes of the same four built-in replies for every `seller_id`; the app writes their words. |
| `StreamChat` | Not implemented here (`Unimplemented` from the embedded server). The gateway serves it by forwarding to `ai`. |

Paging: `page_size` is 1..100; anything outside falls back to the default (20 for `ListThreads`, 50 for messages
and search); `next_cursor` is the next page number as a string. A message that arrives between two
`GetThreadMessages` calls moves older ones to later pages, so a page can repeat messages the caller
has: merge by message id, as the buyer app does.

Consumes: `platform.listing.v1.ListingService/GetListing` from `listing` (`UPSTREAM_LISTING_ADDR`),
`platform.identity.v1.PublicProfileService/GetPublicProfiles` from `identity` (`UPSTREAM_IDENTITY_ADDR`) for the display name
of the sender (300 ms, as `service-chat` with scope `identity.read`; without a name the message stores none),
only in `GetOrCreateThread`, forwarding the caller's principal with the SDK's fixed 2 s timeout.
The client connects lazily and is not a readiness check: a `listing` outage fails only thread
creation. Threads stored before the owner check (some with an empty `listing_id`) stay readable
and writable by their participants.

## 2. Events

| Direction | Topic | Type | Key | Notes |
|---|---|---|---|---|
| Produces | `KAFKA_CHAT_TOPIC` (default `chat.events`) | `platform.chat.v1.ChatMessage` inside `platform.events.v1.EventEnvelope` | `thread_id` | One per stored message. The payload also carries `recipient_id` (the other participant) and `seller_id`, populated only on events. |
| Consumes | `IDENTITY_EVENTS_TOPIC` (default `identity.events`), group `KAFKA_ERASURE_CONSUMER_GROUP` (default `chat.erasure`) | `platform.identity.v1.UserErased` | user id | Other types are skipped. Empties the text, sender name and `payload` of the user's sent messages and marks them `erased`, empties the thread preview and sets `last_message_erased` where the user sent the last message, and empties the listing title and image key of the threads where the user is the seller, in one transaction; idempotent. A malformed record goes to `<topic>.chat.dlq`, and so does a record that keeps failing for 25 s (one record per poll) (`internal/events/identity.go`, `internal/store/erase_pg.go`). |

How it is published (ADR-0002, outbox pattern as in ADR-0009):

1. `SaveMessage` inserts the message, updates the thread and inserts a `chat_outbox_events`
   row in **one transaction** (`events.BuildMessageOutboxRow`). The RPC never touches Kafka.
2. The relayer (`packages/go/pkg/outbox`) polls every `OUTBOX_POLL_INTERVAL`, claims pending rows with
   `FOR UPDATE SKIP LOCKED` under an `OUTBOX_CLAIM_LOCK` lease, produces the stored
   envelope bytes to Kafka, waits for the ack and marks them `published`.
3. On failure the row is retried with exponential backoff (1s doubling, capped at 5m) and no attempt
   limit. Only an error that is permanent for the record (for example too large) parks it with `status='failed'`;
   it then blocks later events of the same thread until an operator requeues it with
   `packages/go/cmd/outbox-requeue -table chat_outbox_events` (`docs/runbooks/alerts.md`, "OutboxRowsParked").

Delivery is **at-least-once**. `event_id` is deterministic (`events.ChatMessageEventID`, a
UUIDv5 of the message id), so consumers dedupe on it. Per-thread order holds because the key
is `thread_id` and a row is published only after every older row of its thread (`seq` order).

The relayer is the `packages/go` outbox relayer and always runs with the server; rows are written by `Store.EnqueueTx` in the message transaction.

Known consumers: `notification` (group `notification.chat`, dead-letter topic
`chat.events.dlq`), which creates a CHAT notification for the recipient, and `gateway` (no group),
which tells the open live room of the thread.

## 3. Data

Database `chat_db`, role `chat_app`, which reads and writes rows only (the shared `postgres` instance in compose). The schema is
`contexts/messaging/migrations/chat/0001_init`, `0002_erased_flags` and `0003_message_checks` (CHECKs of the type and the length), each with a down file.

| Table | Purpose |
|---|---|
| `chat_threads` | Thread with listing context, last message, `unread_count_buyer`, `unread_count_seller`. Unique `uq_chat_threads_parties`. |
| `chat_messages` | Messages (FK to thread, cascade delete), with `message_type`, `listing_id`, `payload`. |
| `chat_outbox_events` | Outbox (the `packages/go/pkg/outbox` schema): `event_id` PK, `aggregate_id` (thread id), `payload` (envelope bytes), `status` (`pending`/`published`/`failed`), `attempts`, `available_at`, `locked_until`, `error`. |

## Deploying the go-sdk v1 outbox

The service holds no migration. The image `agora-messaging-migrations` (`infra/docker/migrations.Dockerfile`, argument `chat`)
applies the SQL as the role `chat_owner`, and exits non-zero on failure or a dirty state. Deploy order: run it (compose
`chat-migrate`) first, then start the new `server`. `app.Run` never migrates and fails
boot when Postgres is unreachable.

## 4. Configuration

Loaded by the `packages/go` config (`internal/config/config.go`); `.env.example` mirrors it.

| Variable | Meaning |
|---|---|
| `GRPC_HOST`, `GRPC_PORT` | gRPC bind (`GRPC_PORT` is required, no default; `.env.example`: `50057`) |
| `GRPC_REFLECTION_ENABLED` | gRPC reflection, default `false`; refused unless `ENV` is `local` or `test` |
| `SHUTDOWN_GRACE`, `SHUTDOWN_DRAIN_DELAY` | Graceful shutdown timings |
| `ENV`, `LOG_LEVEL`, `LOG_JSON` | Runtime and logging |
| `DATABASE_URL`, `DB_MAX_CONNS` | Postgres (`chat_db`) |
| `UPSTREAM_LISTING_ADDR` | `listing` gRPC address (required, no default) |
| `UPSTREAM_IDENTITY_ADDR` | `identity` gRPC address (required, no default) |
| `KAFKA_BROKERS` | Comma-separated seeds; default `localhost:9092`, required in staging and prod |
| `KAFKA_CHAT_TOPIC` | Event topic, default `chat.events` |
| `IDENTITY_EVENTS_TOPIC` | Erasure source topic, default `identity.events` |
| `KAFKA_ERASURE_CONSUMER_GROUP` | Erasure consumer group, default `chat.erasure` |
| `LOG_KEY_FP_SECRET` | HMAC secret for `key_fp` log fields of the erasure consumer |
| `OUTBOX_POLL_INTERVAL`, `OUTBOX_BATCH_SIZE`, `OUTBOX_CLAIM_LOCK` | Relayer tuning |
| `OTEL_ENABLED`, `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_SERVICE_NAME` | Tracing |

Startup fails if Postgres is unreachable.

## 5. Run locally

Root compose, from the repo root. `chat` depends on `chat-migrate` and
`redpanda-init` (which creates `chat.events` and `chat.events.dlq`), so the shared `postgres`
and `redpanda` services must be available from the compose files:

```bash
docker compose up -d --build chat
```

Compose sets `KAFKA_BROKERS`, `DATABASE_URL`, `GRPC_PORT`, `GRPC_REFLECTION_ENABLED`, `UPSTREAM_LISTING_ADDR`, `UPSTREAM_IDENTITY_ADDR` and `ENV`.

Standalone: run `make migrate UNIT=contexts/messaging/chat` against a reachable `chat_db` with a `DATABASE_URL` of the login `chat_migrator`, copy `.env.example` to `.env` and
export it (the binary does not load `.env` itself), then `go run ./cmd/server`. Go (1.26) and `buf`
run on the host, per the root `AGENTS.md`.

## 6. Build, test and lint

The root `Makefile` runs the gate: `make check UNIT=contexts/messaging/chat`.

| Task | Command |
|---|---|
| Build | `make build UNIT=contexts/messaging/chat` (image: `make docker UNIT=contexts/messaging/chat`, built by `infra/docker/go.Dockerfile`) |
| Test | `make test UNIT=contexts/messaging/chat` (`go test -race ./...`) |
| Lint | `make lint UNIT=contexts/messaging/chat` |
| Postgres tests | Start their own container through `packages/go/pkg/testkit`; skipped without Docker, except in `make check`, where they must run |
| Regenerate stubs | `make proto` (writes `packages/go/gen`) |

## 7. Spec and verification

- `FEATURES.yaml` in this directory declares 109 features: 2 `automated`, covered by the feature files in
  `e2e/tests/e2e/features/chat/`, and 107 `not-testable`, covered by the tests their entries list.
- Gates: `make -C e2e features-check` (manifest and coverage) and
  `make -C e2e spec-check CHANGE=<id>` (every scenario of an OpenSpec change has a
  green e2e).
- Changes go through OpenSpec (`openspec/changes/<id>`) per the root README's ASDLC and
  `AGENTS.md` section 9b. The notification side of `chat.events` is specified in
  `openspec/changes/archive/2026-10-09-notify-chat-and-shipment`.

## 8. Gotchas

- The stubs in `packages/go/gen` are shared by every Go unit and gitignored. Run `make proto` after a clone and after a proto change;
  the build, the tests and the image build fail without them. Never hand-edit them.
- The contract is `contracts` (ADR-0021). Change it there and regenerate; `contracts/buf.gen.yaml` covers every package.
- `recipient_id` and `seller_id` exist only on the event payload; RPC responses leave them empty.
- Search is `ILIKE '%query%'` with `%`, `_` and `\` in the query escaped, and has no supporting index.
- Authorization is only the handler and service participant checks; there are no scope checks.

## 9. Known gaps

- Sellers cannot write their own quick replies.
- `SendMessage` does not check that the `listing_id` of a listing card names a real listing.
- The live push covers the open conversation only: the thread list and the unread counts change on a page load.
- `StreamChat` is an unimplemented seed RPC in this service.

## 10. Links

- Root `AGENTS.md`: the rules (database per service, contract as source of truth, Kafka for events).
- `docs/adr/0001-proto-distribution.md`, `0002-async-broker.md`,
  `0003-auth-model.md`, `0009-payment-order-event-integration.md` (outbox pattern).
