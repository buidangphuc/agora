# notification

Go gRPC service (port `:50058`) that owns the in-app notification inbox, price-drop and
back-in-stock alert subscriptions, and per-user notification preferences. It also runs six
Kafka consumers that turn domain events into inbox notifications, a seventh that sends account mails and an eighth that erases a deleted user's rows. It is deployed in the root
compose stack. Bounded context: notifications. It owns the `notification_db` database.

It also delivers account mails (the links that confirm an email address and reset a password) through a sender port. The only
adapter is the mock `mail`, which writes to the table `mock_mails`; no real email, push or SMS exists.

## Contract

Service `platform.notification.v1.NotificationService` (contract in `contracts/platform/notification/v1/`).
The service is reached through `gateway`, which forwards a resolved Principal as
`x-principal-id`, `x-principal-type` and `x-principal-scopes` metadata (ADR-0003).

**Authorization rule for every RPC** (`auth.RequireUser`, called in `internal/rpc/notification.go`): no principal, an
anonymous principal or an empty id gives `Unauthenticated`; a non-user (service) principal gives
`PermissionDenied`; otherwise the principal id is the user and every query is scoped to it. No RPC calls
`RequireScopes`, so no scope is checked.

| RPC | Behaviour |
|---|---|
| `ListNotifications` | Caller's notifications, newest first. `page_size` defaults to 20 (maximum 100), `page_number` to 1 (1-based); returns `total_unread`, the caller's unread count regardless of page (equal to `GetUnreadCount`). `audience` (`BUYER` or `SELLER`) limits the list and the count to that inbox, unset means both, an unknown number is `InvalidArgument`. |
| `MarkAsRead` | Empty `id` marks all of the caller's notifications read, or those of `audience`. A non-empty id that is missing or belongs to another user gives `NotFound`. |
| `GetUnreadCount` | Caller's unread count, of `audience` when set. |
| `SubscribeAlert` | `listing_id` and a non-`UNSPECIFIED` `AlertType` are required. Idempotent per (user, listing, type). |
| `UnsubscribeAlert` | Idempotent; an unknown or foreign id is a no-op success, an empty one `InvalidArgument`. |
| `ListAlertSubscriptions` | Caller's subscriptions. |
| `GetNotificationPrefs` | Stored prefs, or defaults when the user has none (`prefs.DefaultPrefs`). |
| `UpdateNotificationPrefs` | Upserts `type_enabled` (keyed by `NotificationType` enum name). `NOTIFICATION_TYPE_MONEY: false` is `InvalidArgument` and stores nothing; `true` is not stored. |

The gRPC server registers the standard health service; reflection only when `GRPC_REFLECTION_ENABLED` is set in a local ENV.

**Consumes (outbound gRPC)**, for chat sender names (`internal/names/names.go`). It calls as a
service principal `service-notification` with scopes `shop.read,identity.read`:

| Upstream | RPC | Env |
|---|---|---|
| `shop` | `ShopService.BatchGetShops` by owner id (shop name, when the sender is the thread's seller) | `UPSTREAM_SHOP_ADDR` |
| `identity` | `PublicProfileService.GetPublicProfiles` (user display name) | `UPSTREAM_IDENTITY_ADDR` |

Each lookup has a 2 s timeout. A seller without an answer from `shop` gets no name, never that of the
profile. A buyer whose lookup fails gets no name either. The notification is still created. Connections are lazy.

For account mails it calls `identity` `AccountMailService.IssueAccountMail` on a connection of its own with the scope
`identity.mail` only and a 2 s timeout (`internal/mail/issuer.go`). `FAILED_PRECONDITION` means that the mail is not
deliverable any more: the event is acknowledged without a mail.

## Events

Consumed only (it produces no events except dead-letter records). Each record value is a marshalled
`platform.events.v1.EventEnvelope`; `event_id` is required.

| Topic | Envelope `type` | Effect | DLQ |
|---|---|---|---|
| `listing.events` | `platform.listing.v1.ListingChanged`; `platform.listing.v1.ListingStockChanged` | `ListingChanged` self-diffs the snapshot against the stored last-seen price and stock. A price decrease notifies `PRICE_DROP` subscribers; a stock move from 0 to positive notifies `BACK_IN_STOCK` subscribers. A first-ever snapshot (no prior) never fires. `ListingStockChanged` (caused by orders) only stores the last-seen stock, creating the baseline for an unseen listing, and never fires back-in-stock, so only a seller edit that takes stock from 0 to positive alerts. It also sends the owner one `SYSTEM` low-stock notification when stock falls to `LOW_STOCK_THRESHOLD` or below, re-armed when stock rises above it (state in `listing_low_stock_state`). A `ListingChanged` with status `PUBLISHED`, `REJECTED` or `BANNED` and a newer `moderation.decided_at` than the stored one sends the owner one `SYSTEM` notice with the reason and the link `/seller/{listing_id}/edit`; the reason `seller_enforcement` sends none, and a decision without a `seller_id` is ignored (state in `listing_decision_seen`). | `listing.events.dlq` |
| `chat.events` | `platform.chat.v1.ChatMessage` | One `CHAT` notification to `recipient_id` (never the sender; skipped if `recipient_id` is empty). Link `/chat/{thread_id}`. `params` holds `sender_name` when known and `message_excerpt` (120 characters). The sender is stored as `actor_id`; for an erased sender the notice holds only `sender_erased`. | `chat.events.dlq` |
| `identity.events` (`IDENTITY_EVENTS_TOPIC`) | `platform.identity.v1.UserErased` | Deletes the user's `notifications`, `alert_subscriptions`, `notification_prefs` and `mock_mails` rows, leaves only `sender_erased` in the chat notices it sent to others, and remembers a hash of the id for 14 days, all in one transaction (`internal/store/erase_pg.go`). Group `KAFKA_ERASURE_CONSUMER_GROUP`. | `identity.events.notification.dlq` |
| `identity.events` | `platform.identity.v1.AccountMailRequested` | Fetches address and link token from `identity`, renders the text from the table by language and purpose (`internal/mail/template.go`, Vietnamese only) and hands it to the sender. Logs carry the mail id only. Own group `KAFKA_ACCOUNT_MAIL_CONSUMER_GROUP`, so a failing mail never delays erasure. A second delivery sends a second mail, and only its link then works. | `identity.events.notification-mail.dlq` |
| `order.events` | `platform.order.v1.OrderShipped` | One `ORDER` notification to `buyer_id` with the code `ORDER_SHIPPED_BUYER` and `params` `order_id` and `tracking_code` (unset when blank); no carrier. Link `/account/orders/{order_id}`. The other order types are listed below. | `order.events.dlq` |
| `logistics.events` (`LOGISTICS_EVENTS_TOPIC`) | `platform.logistics.v1.ParcelMoved` | Only parcels to the buyer. `OUT_FOR_DELIVERY`, `DELIVERED` and `DELIVERY_FAILED` tell the buyer (codes `PARCEL_OUT_FOR_DELIVERY_BUYER`, `PARCEL_DELIVERED_BUYER`, `PARCEL_DELIVERY_FAILED_BUYER`, the last with `parcel_reason`); `RETURNING` tells the buyer and the seller (`PARCEL_RETURNING_BUYER`, `PARCEL_RETURNING_SELLER`). `params` holds `order_id` and `tracking_code`. Every other state, and every other type, is ignored. Group `NOTIFICATION_PARCEL_CONSUMER_GROUP`. | `logistics.events.notification.dlq` (`LOGISTICS_EVENTS_DLQ_TOPIC`) |
| `payment.events` (`PAYMENT_EVENTS_TOPIC`) | `platform.payment.v1.PayoutChanged`; `platform.payment.v1.SellerBalanceChanged`; `platform.payment.v1.UnmatchedMoneyChanged` | Notices about the money of a seller and money that fits no order (below). Every other type of the topic is acknowledged before the database is asked. Group `NOTIFICATION_PAYMENT_CONSUMER_GROUP`; a new group reads the topic from its beginning. | `payment.events.notification.dlq` (`PAYMENT_EVENTS_DLQ_TOPIC`) |
| `referral.events` | `platform.referral.v1.ReferralRewardReleased` | One `PROMOTION` notification to the inviter (`referrer_id`) with `params.xu`, never the invited account. Link `/account/referral`. Other types are ignored. Topic, group `notification.referral` and DLQ are fixed. | `referral.events.notification.dlq` |

Every notice is a `NotificationCode` with `NotificationParams` and no sentence of its own; the reader writes the words and the
dates. The Go code of `internal/events` holds no Vietnamese text (`no_sentence_test.go`).

Order-work notifications. In addition to `OrderShipped`, the `order.events` consumer writes these `ORDER` notices:

| Event | Code | Reader | `params` | Link |
|---|---|---|---|---|
| `OrderPlaced` (COD), `OrderPaidEvent` | `ORDER_PLACED_SELLER` | seller | `order_id`, `amount` (money and xu), `currency`, `deadline` (ship by) | `/seller/orders/{order_id}` |
| `OrderPaymentReminder` | `ORDER_PAYMENT_DUE_BUYER` | buyer | `order_id`, `amount`, `currency`, `deadline` (pay by) | `/checkout/pay/{order_id}` |
| `OrderShipReminder` | `ORDER_SHIP_OVERDUE_SELLER` | seller | `order_id`, `deadline` (ship by, when set) | `/seller/orders/{order_id}` |
| `OrderCompleted` | `ORDER_COMPLETED_BUYER` | buyer | `order_id`, `deadline` (end of the return window) | `/account/orders/{order_id}` |

Notices about money. `ReturnChanged`, `UndoDecided` and `UndoProgressed` are read by their `stage` (`internal/events/undo_notices.go`);
the table of event, stage, reader and code is in the design of the change `undo-feedback-contract`, with the rows that the design of
the change `return-lines-contract` changes: a new claim without goods gives the seller code 120 instead of 9, a claim that gives back
neither money nor xu gives the buyer code 121, and codes 9, 107 and 109 carry the returned `units`. Disputes and rulings
(`internal/events/dispute_notices.go`, codes 130 to 137) follow the table of the design of the change `dispute-contract` (132 and 134 of a decision carry the returned `units`), which is
asked first; they are read from the same three events, and no event of `engagement` is read. An unset or unknown stage tells
nobody. Codes 9, 27, 28, 100 to 118, 120 and 121 and 130 to 137 have the type `MONEY`, which ignores the preferences. Whoever acted (`actor_is_buyer`,
`actor_is_seller`) gets nothing. The notices of one event are written in one transaction. The notice of late money and that of a
delay are written once per undo (marks `notification.order.late-money` and `notification.order.delay` in `processed_events`).

The `payment.events` consumer (`internal/events/payment_notices.go`) gives each event at most one notice of type `MONEY`, for the
seller or buyer that it names; the table of event, reader, code, parameters and link is in the design of the change
`notices-of-seller-money`. Payouts are 150 to 153, a released order 154, a debt that opens and closes 155 and 156, a correction 157
and 158 (by the sign of its amount), money that fits no order 160 to 163. Money that goes back is announced only by the event with
version 1 and its delay only by the one with version 2, so a retry by staff tells nothing again. An event without a reader is
acknowledged with a warning; a released order without its id is dead-lettered.

Audience. Every notice is for the person as `BUYER` or as `SELLER`: codes of orders and parcels by the ending of their name, price
drop, back in stock and referral reward for the buyer, low stock and listing decisions for the seller, a chat notice for the seller
when its reader is the seller of the thread.

Erased readers. No notice of `order.events` or `logistics.events` is stored for a reader who was erased: the event marks the account
(`buyer_erased`, `seller_erased`), the erasure hash is looked up under the eraser's lock, and a parcel reader id of 64 hex characters
(the hash that `logistics` sends) is dropped. For `payment.events` the erasure hash is looked up under the same lock. The hash is
kept for 14 days, so put a dead-lettered event of `payment.events` back only within 14 days after its `changed_at`.

Delivery discipline (`internal/events/`, on `packages/go/pkg/consume`): auto-commit is off, and an offset advances only after the record
is applied or dead-lettered. A transient error is retried with backoff for 25 s from its first failure (one record per poll), then the record is dead-lettered; a `consume.Permanent` error (bad envelope or payload,
missing ids) goes to the DLQ at once. Chat, order, parcel and referral notifications honour the recipient's `type_enabled` pref (a type
with no stored setting counts as enabled), except those of type `MONEY`. Listing alerts, the low-stock notification and the moderation notice do not check prefs.

Idempotency: a ledger keyed by (`consumer`, `event_id`) in `processed_events`, written in the same
transaction as the effect. Consumer names: `notification.listing`, `notification.chat`, `notification.order`, `notification.parcel`, `notification.payment`, `notification.referral`.

The consumers always start with the service. Brokers are shared by all eight; topic, DLQ and group are per consumer.

## Data

Database `notification_db` on the shared Postgres (role `notification_app`, which reads and writes rows only). The
migrations are in `contexts/messaging/migrations/notification` (golang-migrate format): `0001_init` creates the schema, `0002_erased_senders` adds the sender of a chat notice (chat notices older than it get a neutral text), `0003_notice_codes` adds `code` and `params`, `0004_notice_audience` empties `notifications` and adds `audience`, `0005_drop_sentences` drops `title` and `body`, and `0006_code_checks` limits the stored type, code and alert type to the values of the contract. The service holds no migration and never migrates at boot; the
image `agora-messaging-migrations` (`infra/docker/migrations.Dockerfile`) applies it as the role `notification_owner`, and exits non-zero on failure or a dirty state.
The `notification-migrate` job in `infra/compose/services.yaml` runs before the service starts.

| Table | Notes |
|---|---|
| `notifications` | `id`, `user_id`, `type` (int), `link_url`, `is_read`, `created_at`, `actor_id` (sender of a chat notice, nullable), `code` (int), `params` (JSONB of `NotificationParams`), `audience` (1 buyer, 2 seller, required); indexes `(user_id, created_at DESC, id DESC)`, `(user_id, audience, created_at DESC, id DESC)` and `actor_id`. |
| `notification_erased_users` | SHA-256 of an erased user id and `erased_at`. A late chat event of that sender stores a notice with only `sender_erased`, and no order, parcel or payment notice is stored for that reader. Deleted after 14 days (at start and hourly). |
| `alert_subscriptions` | Unique `(user_id, listing_id, type)`; index `(listing_id, type)` used by the listing consumer. |
| `notification_prefs` | One row per user: `prefs` JSONB and `updated_at`. |
| `processed_events`, `listing_last_seen` | Durable consumer state: dedupe ledger `(consumer, event_id)`, and last `price` (BIGINT) and `stock` (INT) per listing, each nullable (null means unknown prior). |
| `mock_mails` | Mails of the mock sender: `user_id`, `to_address`, `subject`, `body` (holds a live link), `created_at`. Deleted after 24 hours (at start and hourly) and on erasure. |
| `listing_low_stock_state` | Per listing: `seller_id`, `title`, and `low` (whether stock is currently at or below the threshold). |
| `listing_decision_seen` | Per listing: `decided_at` of the last moderation decision the seller was told about. Deleted with the listing. |

Notification ids are `noti_` and alert ids `alert_` followed by a full UUID.

Consumer state is durable, so a restart neither re-notifies a redelivered event nor loses the price and stock
baseline. The service always wires the Postgres stores.

## Configuration

Read from the environment through `internal/config` (`packages/go` groups plus the notification group). `.env.example`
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
| `UPSTREAM_SHOP_ADDR` | none | Required in every ENV. |
| `UPSTREAM_IDENTITY_ADDR` | none | Required in every ENV. |
| `LISTING_EVENTS_TOPIC` / `LISTING_EVENTS_DLQ_TOPIC` | `listing.events` / `listing.events.dlq` | |
| `NOTIFICATION_LISTING_CONSUMER_GROUP` | `notification.listing` | |
| `CHAT_EVENTS_TOPIC` / `CHAT_EVENTS_DLQ_TOPIC` | `chat.events` / `chat.events.dlq` | |
| `NOTIFICATION_CHAT_CONSUMER_GROUP` | `notification.chat` | |
| `ORDER_EVENTS_TOPIC` / `ORDER_EVENTS_DLQ_TOPIC` | `order.events` / `order.events.dlq` | |
| `NOTIFICATION_ORDER_CONSUMER_GROUP` | `notification.order` | |
| `LOGISTICS_EVENTS_TOPIC` / `LOGISTICS_EVENTS_DLQ_TOPIC` | `logistics.events` / `logistics.events.notification.dlq` | |
| `NOTIFICATION_PARCEL_CONSUMER_GROUP` | `notification.parcel` | |
| `PAYMENT_EVENTS_TOPIC` / `PAYMENT_EVENTS_DLQ_TOPIC` | `payment.events` / `payment.events.notification.dlq` | |
| `NOTIFICATION_PAYMENT_CONSUMER_GROUP` | `notification.payment` | |
| `IDENTITY_EVENTS_TOPIC` | `identity.events` | Erasure source topic. |
| `KAFKA_ERASURE_CONSUMER_GROUP` | `notification.erasure` | |
| `KAFKA_ACCOUNT_MAIL_CONSUMER_GROUP` | `notification.account-mail` | |
| `BUYER_APP_URL` | `http://localhost:3000` | Base of the links in mails: absolute, no query or fragment, https in staging and prod. A feature environment sets it to its own buyer port (`tools/devenv/agora_env.py`). |
| `MOCK_DATA` | empty | `mail` writes mails to `mock_mails` (compose sets it); any other name fails boot; refused in staging and prod. |
| `LOW_STOCK_THRESHOLD` | `5` | Integer in [0, 2147483647]; anything else fails load. |

## Run locally

Root compose (shared Postgres, Redpanda, migrate job, service), from the repo root:

```bash
docker compose up -d --build notification   # pulls in postgres, redpanda-init and notification-migrate
```

The service container sets `KAFKA_BROKERS=redpanda:9092` (topic, group and DLQ names keep
their defaults) and `UPSTREAM_SHOP_ADDR=shop:50068` / `UPSTREAM_IDENTITY_ADDR=identity:50053`. It
publishes no host port; the gateway reaches it at `notification:50058`. There is no `--profile jobs`
component.

Standalone, from the repository root (needs a reachable Postgres; `ENV`, `GRPC_PORT`, `DATABASE_URL`,
`UPSTREAM_SHOP_ADDR` and `UPSTREAM_IDENTITY_ADDR` are required):

```bash
make proto                                        # see Gotchas
export ENV=local GRPC_PORT=50058 UPSTREAM_SHOP_ADDR=localhost:50068 UPSTREAM_IDENTITY_ADDR=localhost:50053
export DATABASE_URL='postgres://notification_app:notification_app_pass@localhost:5432/notification_db?sslmode=disable'
DATABASE_URL='postgres://notification_migrator:notification_migrator_pass@localhost:5432/notification_db?sslmode=disable' make migrate UNIT=contexts/messaging/notification
make run UNIT=contexts/messaging/notification     # go run ./cmd/server
```

Set `KAFKA_BROKERS=<host:port>` for the consumers (the root compose Redpanda
exposes `19092` on the host per `AGENTS.md`).

## Build, test and lint

```bash
make proto                    # once, and after any proto change
make build UNIT=contexts/messaging/notification
make test UNIT=contexts/messaging/notification    # go test -race ./...
make check UNIT=contexts/messaging/notification   # the gate: vet, lint, tests, .env.example check
```

The Postgres tests start their own container through `packages/go/pkg/testkit`; they are skipped without Docker,
except in `make check`, where they must run. `infra/docker/go.Dockerfile` with `UNIT=contexts/messaging/notification` builds the image; it expects `packages/go/gen`
to exist.

## Spec and verification

- Feature manifest: `FEATURES.yaml` (240 features: 5 `automated`, 235 `not-testable`). Each `automated` feature has a `covered_by` scenario in `e2e`.
- Verify coverage: `make -C e2e features-check`; verify a change:
  `make -C e2e spec-check CHANGE=<id>`.
- Changes go through OpenSpec (`openspec/changes/<id>` at the repo root), per the root README's ASDLC.
  Related changes: `notify-chat-and-shipment`, `notification-delivery-hardening`, `parcel-notices`.

## Gotchas

- The stubs in `packages/go/gen` are shared by every Go unit and gitignored. Run `make proto` after a clone and after a proto change;
  the build, the tests and the image build fail without them. Never hand-edit them.
- The contract is `contracts` (ADR-0021). Change it there and regenerate; `contracts/buf.gen.yaml` covers every package.
- The chat consumer ignores the event's `sender_name` and looks the name up itself.

## Known gaps

- **No real mail sender.** Without `MOCK_DATA=mail` every account mail is dead-lettered, so an address stays pending and nobody can reset a password.
- `NOTIFICATION_TYPE_PROMOTION` notifications are never produced by this service.
- **No scope checks.** Handlers only require a user principal; no RPC calls
  `RequireScopes`. The service trusts the gateway-forwarded principal metadata.
- **Listing alerts ignore preferences.** Only chat, order, parcel and referral notifications check `type_enabled`; low-stock ones do not either.

## Links

- Repo rules and port map: [`../../../AGENTS.md`](../../../AGENTS.md)
- ADRs in `../../../docs/adr/`: `0001-proto-distribution`, `0002-async-broker`, `0003-auth-model`
