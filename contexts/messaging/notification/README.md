# team-notification

Go gRPC service (port `:50058`) that owns the in-app notification inbox, price-drop and
back-in-stock alert subscriptions, and per-user notification preferences. It also runs three
Kafka consumers that turn domain events into inbox notifications. It is deployed in the root
compose stack. Bounded context: notifications. It owns the `notification_db` database.

It sends nothing outside the inbox: no email, push or SMS exists in the code.

## Contract

Service `platform.notification.v1.NotificationService` (contract in `platform-core/packages/proto/platform/notification/v1/`).
The service is reached through `team-gateway`, which forwards a resolved Principal as
`x-principal-id`, `x-principal-type` and `x-principal-scopes` metadata (ADR-0003).

**Authorization rule for every RPC** (`callerUserID`, `internal/handler/notification.go`): no principal, an
anonymous principal or an empty id gives `Unauthenticated`; a non-user (service) principal gives
`PermissionDenied`; otherwise the principal id is the user and every query is scoped to it. No RPC calls
`RequireScopes`, so no scope is checked.

| RPC | Behaviour |
|---|---|
| `ListNotifications` | Caller's notifications, newest first. `page_size` defaults to 20, `page_number` to 1 (1-based); returns `total_unread`, the caller's unread count regardless of page (equal to `GetUnreadCount`). |
| `MarkAsRead` | Empty `id` marks all of the caller's notifications read. A non-empty id that is missing or belongs to another user gives `NotFound`. |
| `GetUnreadCount` | Caller's unread count. |
| `SubscribeAlert` | `listing_id` and a non-`UNSPECIFIED` `AlertType` are required. Idempotent per (user, listing, type). |
| `UnsubscribeAlert` | Idempotent; a missing or foreign id is a no-op success. |
| `ListAlertSubscriptions` | Caller's subscriptions. |
| `GetNotificationPrefs` | Stored prefs, or defaults when the user has none (`service.DefaultPrefs`). |
| `UpdateNotificationPrefs` | Upserts `type_enabled` (keyed by `NotificationType` enum name) and `digest_freq`. |

The gRPC server registers the standard health service; reflection only when `GRPC_REFLECTION_ENABLED` is set in a local ENV.

**Consumes (outbound gRPC)**, only for chat sender names (`internal/upstream/names.go`). It calls as a
service principal `service-team-notification` with scopes `listing.read,identity.read`:

| Upstream | RPC | Env |
|---|---|---|
| team-domain | `ListingService.BatchGetStorefronts` (shop display name, when the sender is the thread's seller) | `UPSTREAM_DOMAIN_ADDR` |
| team-identity | `PublicProfileService.GetPublicProfiles` (user display name) | `UPSTREAM_IDENTITY_ADDR` |

Each lookup has a 2 s timeout; any failure falls back to the label `Người dùng` and the notification is
still created. Connections are lazy.

## Events

Consumed only (it produces no events except dead-letter records). Each record value is a marshalled
`platform.events.v1.EventEnvelope`; `event_id` is required.

| Topic | Envelope `type` | Effect | DLQ |
|---|---|---|---|
| `listing.events` | `platform.listing.v1.ListingChanged`; `platform.listing.v1.ListingStockChanged` | `ListingChanged` self-diffs the snapshot against the stored last-seen price and stock. A price decrease notifies `PRICE_DROP` subscribers; a stock move from 0 to positive notifies `BACK_IN_STOCK` subscribers. A first-ever snapshot (no prior) never fires. `ListingStockChanged` (caused by orders) only stores the last-seen stock, creating the baseline for an unseen listing, and never fires back-in-stock, so only a seller edit that takes stock from 0 to positive alerts. It also sends the owner one `SYSTEM` low-stock notification when stock falls to `LOW_STOCK_THRESHOLD` or below, re-armed when stock rises above it (state in `listing_low_stock_state`). | `listing.events.dlq` |
| `chat.events` | `platform.chat.v1.ChatMessage` | One `CHAT` notification to `recipient_id` (never the sender; skipped if `recipient_id` is empty). Link `/chat/{thread_id}`. | `chat.events.dlq` |
| `identity.events` (`IDENTITY_EVENTS_TOPIC`) | `platform.identity.v1.UserErased` | Deletes the user's `notifications`, `alert_subscriptions` and `notification_prefs` rows (`internal/store/erase_pg.go`). Group `KAFKA_ERASURE_CONSUMER_GROUP`. | `identity.events.notification.dlq` |
| `order.events` | `platform.order.v1.OrderShipped` | One `ORDER` notification to `buyer_id` with carrier and tracking code. Link `/account/orders/{order_id}`. The other order types are listed below. | `order.events.dlq` |

Order-work notifications. In addition to `OrderShipped`, the `order.events` consumer turns these envelope
types (`platform.order.v1.*`) into `ORDER` notifications: `OrderPlaced` (COD orders), `OrderPaidEvent`,
`OrderPaymentReminder`, `OrderCancelled` (unpaid-order expiry), `OrderCompleted`, `ReturnRequested` and
`ReturnRefunded`. Low-stock state is kept durably per listing and compared with `LOW_STOCK_THRESHOLD`.
The payment deadline and the return deadline in these bodies are formatted in `Asia/Ho_Chi_Minh`; the zone
database is embedded in the binary (`time/tzdata`).

Delivery discipline (`internal/consumer/`): auto-commit is off, and an offset advances only after the record
is applied or dead-lettered. A transient error is retried with backoff for 25 s from its first failure (one record per poll), then the record is dead-lettered; an `ErrPermanent` error (bad envelope or payload,
missing ids) goes to the DLQ. Chat and order notifications honour the recipient's `type_enabled` pref (a type
with no stored setting counts as enabled). Listing alerts do not check prefs.

Idempotency: a ledger keyed by (`consumer`, `event_id`) in `processed_events`, recorded after the effect
succeeds. Consumer names: `team-notification.listing`, `team-notification.chat`, `team-notification.order`.

The consumers always start with the service. Brokers are shared by all four; topic, DLQ and group are per consumer.

## Data

Database `notification_db` on the shared Postgres (user `notification_svc`). One initial migration,
`internal/store/migrations/0001_init.{up,down}.sql` (golang-migrate format), embedded in the binary. The service does not run it at boot; the
`team-notification-migrate` job in `docker-compose.services.yaml` applies it (`up`) before the service starts.

| Table | Notes |
|---|---|
| `notifications` | `id`, `user_id`, `title`, `body`, `type` (int), `link_url`, `is_read`, `created_at`; index `(user_id, created_at DESC)`. |
| `alert_subscriptions` | Unique `(user_id, listing_id, type)`; index `(listing_id, type)` used by the listing consumer. |
| `notification_prefs` | One row per user: `prefs` JSONB, `digest_freq` int, `updated_at`; index on `digest_freq`. |
| `processed_events`, `listing_last_seen` | Durable consumer state: dedupe ledger `(consumer, event_id)`, and last `price` (BIGINT) and `stock` (INT) per listing, each nullable (null means unknown prior). |
| `listing_low_stock_state` | Per listing: `seller_id`, `title`, and `low` (whether stock is currently at or below the threshold). |

Notification ids are `noti_` and alert ids `alert_` followed by a full UUID.

Consumer state is durable, so a restart neither re-notifies a redelivered event nor loses the price and stock
baseline. The service always wires the Postgres stores.

## Configuration

Read from the environment through `internal/config` (go-sdk groups plus the notification group). `.env.example`
is checked against `Settings` by a test.

| Variable | Default | Notes |
|---|---|---|
| `ENV` | none | Required: `local`, `test`, `staging` or `prod`. |
| `LOG_LEVEL` / `LOG_JSON` | `info` / `true` | |
| `GRPC_HOST` / `GRPC_PORT` | `0.0.0.0` / none | `GRPC_PORT` is required (`.env.example`: `50058`). |
| `SHUTDOWN_GRACE` | `10s` | Go duration. |
| `SHUTDOWN_DRAIN_DELAY` | `0s` | Go duration. |
| `GRPC_REFLECTION_ENABLED` | `false` | Refused unless `ENV` is `local` or `test`. |
| `DATABASE_URL` | none | Required in every ENV. |
| `DB_MAX_CONNS` | `10` | |
| `KAFKA_BROKERS` | `localhost:9092` in a local ENV | Required in staging and prod (comma-separated). |
| `LOG_KEY_FP_SECRET` | local default in a local ENV | Required in staging and prod. |
| `OTEL_ENABLED` / `OTEL_EXPORTER_OTLP_ENDPOINT` / `OTEL_SERVICE_NAME` | `false` / none / none | |
| `UPSTREAM_DOMAIN_ADDR` | none | Required in every ENV. |
| `UPSTREAM_IDENTITY_ADDR` | none | Required in every ENV. |
| `LISTING_EVENTS_TOPIC` / `LISTING_EVENTS_DLQ_TOPIC` | `listing.events` / `listing.events.dlq` | |
| `NOTIFICATION_LISTING_CONSUMER_GROUP` | `team-notification.listing` | |
| `CHAT_EVENTS_TOPIC` / `CHAT_EVENTS_DLQ_TOPIC` | `chat.events` / `chat.events.dlq` | |
| `NOTIFICATION_CHAT_CONSUMER_GROUP` | `team-notification.chat` | |
| `ORDER_EVENTS_TOPIC` / `ORDER_EVENTS_DLQ_TOPIC` | `order.events` / `order.events.dlq` | |
| `NOTIFICATION_ORDER_CONSUMER_GROUP` | `team-notification.order` | |
| `IDENTITY_EVENTS_TOPIC` | `identity.events` | Erasure source topic. |
| `KAFKA_ERASURE_CONSUMER_GROUP` | `team-notification-erasure` | |
| `LOW_STOCK_THRESHOLD` | `5` | Integer in [0, 2147483647]; anything else fails load. |

## Run locally

Root compose (shared Postgres, Redpanda, migrate job, service), from the repo root:

```bash
docker compose up -d --build team-notification   # pulls in postgres, redpanda-init and team-notification-migrate
```

The service container sets `KAFKA_BROKERS=redpanda:9092`, the topic, group and DLQ
names, and `UPSTREAM_DOMAIN_ADDR=team-domain-svc:50051` / `UPSTREAM_IDENTITY_ADDR=team-identity-svc:50053`. It
publishes no host port; the gateway reaches it at `team-notification-svc:50058`. There is no `--profile jobs`
component.

Standalone (needs a reachable Postgres with the migrations applied, and `generated/` present):

```bash
buf generate                                      # see Gotchas
export DATABASE_URL=postgres://notification_svc:notification_pass@localhost:<host-port>/notification_db?sslmode=disable
go run ./cmd/server
```

Set `KAFKA_BROKERS=<host:port>` for the consumers (the root compose Redpanda
exposes `19092` on the host per `AGENTS.md`).

## Build, test and lint

```bash
buf generate                  # once, and after any proto change
go build ./...
go vet ./...
gofmt -l .                    # must print nothing
go test -race ./...
TEST_DATABASE_URL=postgres://... go test ./internal/consumer/...   # also runs durable_state_pg_test.go
```

Without `TEST_DATABASE_URL` the Postgres consumer-state test is skipped; apply `internal/store/migrations/0001_init.up.sql` to that
database first. The root `Makefile` runs the gate (`make check UNIT=contexts/messaging/notification`); there is no CI config of its own, and the commands above are the
local gate. `Dockerfile` builds `./cmd/server` into a distroless image (`golang:1.26`); it expects `generated/`
to exist in the build context.

## Spec and verification

- Feature manifest: `FEATURES.yaml` (136 features: 12 `automated`, 124 `not-testable`). Each `automated` feature has a `covered_by` scenario in `platform-e2e`.
- Verify coverage: `make -C platform-e2e features-check`; verify a change:
  `make -C platform-e2e spec-check CHANGE=<id>`.
- Changes go through OpenSpec (`openspec/changes/<id>` at the repo root), per the root README's ASDLC.
  Related changes: `notify-chat-and-shipment`, `notification-delivery-hardening`.

## Gotchas

- `generated/` is gitignored (root `.gitignore`). Run `buf generate` (uses `buf.gen.yaml`, input `../../../platform-core/packages/proto`, remote
  plugins from buf.build, so it needs network access) before building or testing.
- The contract is `platform-core/packages/proto` (ADR-0021). Change it there and regenerate. A package this unit starts to use
  also goes in the `paths` of `buf.gen.yaml`.
- The chat consumer ignores the event's `sender_name` and looks the name up itself.

## Known gaps

- **No digest delivery.** `digest_freq` is stored and `PrefsService.BundleDigest` / `ListUsersByDigestFreq`
  exist, but nothing calls them: no scheduler runs and no digest notification is ever produced. The code comment
  says wiring the cron is out of scope.
- **`promotion.events` is not consumed.** The topic is created by `redpanda-init`, but no code references it.
  `NOTIFICATION_TYPE_PROMOTION` notifications are never produced by this service.
- **No scope checks.** Handlers only require a user principal; `RequireScopes` exists in
  `internal/interceptor/auth.go` but is not used. The service trusts the gateway-forwarded principal metadata.
- **Listing alerts ignore preferences.** Only chat and order notifications check `type_enabled`.

## Links

- Repo rules and port map: [`../../../AGENTS.md`](../../../AGENTS.md)
- ADRs in `../../../platform-core/docs/ADR/`: `0001-proto-distribution`, `0002-async-broker`, `0003-auth-model`
