# notification-service-runtime Specification

## Purpose
Defines how `notification` starts, loads its settings, uses its dependencies, reports health and serves only the data of the caller.

## Requirements

### Requirement: Settings load from the environment with no dependency enable flags

`config.Load` SHALL build `Settings` from the SDK groups `Runtime`, `GRPC`, `Postgres`, `OTel`, `Kafka` and `LogKeyFP` plus the service fields `LOW_STOCK_THRESHOLD` (default 5), the topic, DLQ topic and consumer-group names of the listing, chat, order and parcel consumers (the parcel ones are `LOGISTICS_EVENTS_TOPIC`, `LOGISTICS_EVENTS_DLQ_TOPIC` and `NOTIFICATION_PARCEL_CONSUMER_GROUP`), `UPSTREAM_SHOP_ADDR` and `UPSTREAM_IDENTITY_ADDR`. It SHALL fail before any resource is opened when `ENV`, `GRPC_PORT` or `DATABASE_URL` is unset, when `KAFKA_BROKERS` or `LOG_KEY_FP_SECRET` is unset in a strict ENV (staging, prod), when `UPSTREAM_SHOP_ADDR` or `UPSTREAM_IDENTITY_ADDR` is unset in any ENV (required, no default and no fallback mode), or when `LOW_STOCK_THRESHOLD` is not an integer in [0, 2147483647]. The service SHALL NOT read `DATABASE_ENABLED`, `KAFKA_ENABLED` or any other dependency enable flag; the only `*_ENABLED` keys are `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED` (default false, refused when `ENV` is strict). `.env.example` SHALL list exactly the keys `Settings` reads.

#### Scenario: A missing DATABASE_URL fails load
- **WHEN** `Load` runs with `ENV=local`, `GRPC_PORT=50058` and no `DATABASE_URL`
- **THEN** it returns an error that names `DATABASE_URL`
- **VERIFIED BY**: `notification` `internal/config` `TestLoadRejectsMissingDatabaseURL`

#### Scenario: Kafka brokers and the key fingerprint secret are required in a strict ENV
- **WHEN** `Load` runs with `ENV=staging` and `KAFKA_BROKERS` unset, then again with `KAFKA_BROKERS` set and `LOG_KEY_FP_SECRET` unset
- **THEN** each call returns an error naming the missing key, and with `ENV=local` both load with the SDK local defaults
- **VERIFIED BY**: `notification` `internal/config` `TestLoadRequiresKafkaBrokersAndKeyFPSecretInStrictEnv`

#### Scenario: Upstream addresses are required in every ENV
- **WHEN** `Load` runs with `ENV=prod` and `UPSTREAM_SHOP_ADDR` unset, then with `UPSTREAM_IDENTITY_ADDR` unset, and with `ENV=local` and each unset in turn
- **THEN** every call returns an error naming the missing key; no `localhost` default is applied
- **VERIFIED BY**: `notification` `internal/config` `TestLoadRequiresUpstreamAddrsInEveryEnv`

#### Scenario: No dependency enable flag exists
- **WHEN** the `Settings` struct tags, `.env.example`, `README.md` and the Go sources under `cmd/` and `internal/` (all inside `contexts/messaging/notification/`) are scanned for `_ENABLED`, `DATABASE_ENABLED`, `KAFKA_ENABLED` and `SHUTDOWN_GRACE_SECONDS`
- **THEN** the only `_ENABLED` matches are `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED`, and the other two names match nowhere; compose and gitops are outside the service directory and are covered by the Deploy track
- **VERIFIED BY**: `notification` `internal/config` `TestNoDependencyEnableFlags`

#### Scenario: Reflection is refused in a strict ENV and off by default
- **WHEN** `Load` runs with `ENV=prod` and `GRPC_REFLECTION_ENABLED=true`, and again with `ENV=local` and the variable unset
- **THEN** the first call returns an error before any group validation, and the second returns `ReflectionEnabled=false`
- **VERIFIED BY**: `notification` `internal/config` `TestLoadRefusesReflectionInStrictEnv`

#### Scenario: The low-stock threshold boundaries
- **WHEN** `LOW_STOCK_THRESHOLD` is `0`, `2147483647`, `-1`, `2147483648` or `abc`
- **THEN** the first two load with that value, and the last three return an error that contains `invalid LOW_STOCK_THRESHOLD`; unset loads 5
- **VERIFIED BY**: `notification` `internal/config` `TestLoadLowStockThreshold`

#### Scenario: .env.example matches Settings
- **WHEN** `config.CheckEnvExample` compares `.env.example` with `Settings`
- **THEN** it reports no missing and no extra key, and `.env.example` lists neither `DATABASE_ENABLED`, `KAFKA_ENABLED` nor `SHUTDOWN_GRACE_SECONDS`
- **VERIFIED BY**: `notification` `internal/config` `TestEnvExampleInSync`

### Requirement: Readiness follows dependencies and liveness does not

The service SHALL register the health checker `postgres` only; Kafka SHALL NOT be a readiness check. The overall health status SHALL be SERVING only while the `postgres` checker passes. The health service name `liveness` SHALL stay SERVING while a checker fails, and SHALL become NOT_SERVING only when shutdown drains. On shutdown the service SHALL drain health first, wait `SHUTDOWN_DRAIN_DELAY`, then stop within `SHUTDOWN_GRACE`. gRPC reflection SHALL be registered only when `GRPC_REFLECTION_ENABLED` is true.

#### Scenario: A database outage flips readiness but not liveness
- **WHEN** Postgres is stopped while the service runs
- **THEN** within 10 s (2 x `healthx.DefaultInterval` of 5 s) the overall status is NOT_SERVING and `liveness` is still SERVING
- **VERIFIED BY**: `notification` `internal/app` `TestReadinessFollowsPostgresLivenessDoesNot`

#### Scenario: A broker outage does not flip readiness
- **WHEN** the test starts `testkit.Redpanda`, runs the service and stops the broker
- **THEN** the overall status stays SERVING for 15 s, no checker named `kafka` exists, and the gRPC server still answers `GetUnreadCount`
- **VERIFIED BY**: `notification` `internal/app` `TestReadinessIgnoresKafka`

#### Scenario: Liveness answers from memory
- **WHEN** 1,000 health `Check` calls for the `liveness` service run while Postgres is down
- **THEN** every call returns SERVING and the p99 latency is under 5 ms
- **VERIFIED BY**: `notification` `internal/app` `TestLivenessCheckLatencyUnder5ms`

#### Scenario: Shutdown drains health first
- **WHEN** the run context is cancelled while a client holds a health `Watch`
- **THEN** the stream receives NOT_SERVING for the overall name and for `liveness` before the server stops
- **VERIFIED BY**: `notification` `internal/app` `TestShutdownDrainsHealthFirst`

#### Scenario: Reflection is off unless enabled
- **WHEN** the server runs with `GRPC_REFLECTION_ENABLED` unset, and again with it `true` and `ENV=local`
- **THEN** a reflection `ListServices` call returns `Unimplemented` the first time and lists `platform.notification.v1.NotificationService` the second time
- **VERIFIED BY**: `notification` `internal/app` `TestReflectionOffByDefault`

#### Scenario: A panicking handler does not kill the process
- **WHEN** a handler panics during a call
- **THEN** the caller receives `Internal` with message `internal error` and the next `GetUnreadCount` call succeeds
- **VERIFIED BY**: `notification` `internal/rpc` `TestPanicReturnsInternalAndServerKeepsServing`

### Requirement: Notification RPCs serve only the calling user's data

Every notification RPC (`ListNotifications`, `MarkAsRead`, `GetUnreadCount`, `SubscribeAlert`, `UnsubscribeAlert`, `ListAlertSubscriptions`, `GetNotificationPrefs`, `UpdateNotificationPrefs`) SHALL resolve the owner with `auth.RequireUser` and scope every query to that user id. A missing or anonymous principal SHALL give `Unauthenticated`; a service principal SHALL give `PermissionDenied`; a notification id that does not exist or belongs to another user SHALL give `NotFound` from `MarkAsRead`, and an empty `id` SHALL mark all of the caller's notifications read, or those of the audience that the request names, and no other user's. `ListNotifications` SHALL order newest first, default `page_size` to 20 and `page_number` to 1, clamp `page_size` to at most 100, and return `total_unread`. A store error SHALL reach the caller only as `Internal` with the message `internal error`.

#### Scenario: A user sees only their own notifications
- **WHEN** users U1 and U2 each have two notifications and U1 calls `ListNotifications`
- **THEN** the response has U1's two notifications newest first, `total_unread` is 2 for unread rows, and none belongs to U2
- **VERIFIED BY**: `notification` `internal/rpc` `TestUsersDoNotSeeEachOthersData`

#### Scenario: Another user's notification id is NotFound
- **WHEN** U1 calls `MarkAsRead` with the id of U2's notification
- **THEN** the call returns `NotFound` and U2's notification is still unread
- **VERIFIED BY**: `notification` `internal/rpc` `TestMarkAsReadOtherUsersNotificationIsNotFound`

#### Scenario: An empty id marks all of the caller's notifications read
- **WHEN** U1 (three unread) and U2 (two unread) exist and U1 calls `MarkAsRead` with an empty `id`
- **THEN** U1's `GetUnreadCount` returns 0 and U2's still returns 2
- **VERIFIED BY**: `notification` `internal/rpc` `TestMarkAsReadEmptyIDMarksAllOfCallerOnly`

#### Scenario: Listing stays fast at 10,000 rows per user
- **WHEN** one user has 10,000 notifications and `ListNotifications`, `GetUnreadCount` and `MarkAsRead` (one id) each run 200 times on Postgres
- **THEN** the p95 latency of each is under 100 ms
- **VERIFIED BY**: `notification` `internal/store` `TestInboxQueriesP95At10kRows`

#### Scenario: Principal types are enforced on every per-user RPC
- **WHEN** each per-user RPC is called with no principal, with an anonymous principal and with a service principal
- **THEN** the first two return `Unauthenticated` and the third returns `PermissionDenied`, and no row is read or written
- **VERIFIED BY**: `notification` `internal/rpc` `TestPerUserRPCsRequireAUserPrincipal`

#### Scenario: The page size is clamped at the boundaries
- **WHEN** `ListNotifications` is called with `page_size` 0, 100, 101 and `page_number` 0 on a user with 150 notifications
- **THEN** the responses hold 20, 100 and 100 notifications, and `page_number` 0 behaves as page 1
- **VERIFIED BY**: `notification` `internal/rpc` `TestListNotificationsPageSizeClamp`

#### Scenario: A store failure is not leaked
- **WHEN** the store returns an error whose text contains a SQL fragment and a user id
- **THEN** the caller receives `Internal` with the message `internal error` and the text appears in the server log only
- **VERIFIED BY**: `notification` `internal/rpc` `TestMapErrsHideInternalCause`

#### Scenario: A unique-key violation maps to AlreadyExists
- **WHEN** a store call fails with SQLSTATE 23505
- **THEN** the caller receives `AlreadyExists`
- **VERIFIED BY**: `notification` `internal/rpc` `TestUniqueViolationMapsToAlreadyExists`

### Requirement: Alert and preference RPCs validate input and are always served

`GetNotificationPrefs` SHALL return, for a user with no stored preferences, the defaults: the six types that can be switched off, all enabled. `NOTIFICATION_TYPE_MONEY` is not among them, because it cannot be switched off (`money-notices`). Preferences SHALL hold the switch per notification type only; the contract keeps number 2 and the name `digest_freq` reserved, because no digest is ever sent. `UpdateNotificationPrefs` SHALL return `InvalidArgument` and store nothing when the request carries no prefs payload (`prefs.ErrNilPrefs`); an empty user id (`alerts.ErrEmptyUser`) SHALL return `InvalidArgument` too. `SubscribeAlert` SHALL require a non-empty `listing_id` and an `AlertType` other than `UNSPECIFIED`, and SHALL be idempotent per `(user, listing, type)`. `UnsubscribeAlert` SHALL require a non-empty `subscription_id`, SHALL succeed when the id is missing or foreign, and SHALL delete only the caller's row. Validation failures SHALL return `InvalidArgument`. These RPCs SHALL be served whenever the service is up; none returns `Unimplemented`.

#### Scenario: Subscribing twice returns the same subscription
- **WHEN** a user calls `SubscribeAlert` twice for the same listing and type
- **THEN** both responses carry the same subscription id and `ListAlertSubscriptions` returns one row
- **VERIFIED BY**: `notification` `internal/rpc` `TestSubscribeAlertIsIdempotent`

#### Scenario: An invalid subscription is rejected
- **WHEN** `SubscribeAlert` is called with an empty `listing_id`, or with `ALERT_TYPE_UNSPECIFIED`
- **THEN** each call returns `InvalidArgument` and no row is created
- **VERIFIED BY**: `notification` `internal/rpc` `TestSubscribeAlertValidationIsInvalidArgument`

#### Scenario: Unsubscribing another user's subscription changes nothing
- **WHEN** U1 calls `UnsubscribeAlert` with U2's subscription id
- **THEN** the call succeeds and U2's subscription still exists
- **VERIFIED BY**: `notification` `internal/rpc` `TestUnsubscribeForeignSubscriptionIsNoOp`

#### Scenario: Preferences default and round-trip per user
- **WHEN** a user with no stored preferences calls `GetNotificationPrefs`, then `UpdateNotificationPrefs` disabling `NOTIFICATION_TYPE_CHAT`
- **THEN** the first response holds the defaults (the six types that can be switched off, all enabled), a second `GetNotificationPrefs` shows CHAT disabled, and another user's preferences are unchanged
- **VERIFIED BY**: `notification` `internal/prefs` `TestUpdateRoundtripAndIsolation_PreferencesDefaultAndRoundTripPerUser`

#### Scenario: A missing prefs payload is rejected
- **WHEN** `UpdateNotificationPrefs` is called with no `prefs` field, and again as a direct call with an empty user id
- **THEN** each returns `InvalidArgument`, and a following `GetNotificationPrefs` still returns the defaults
- **VERIFIED BY**: `notification` `internal/prefs` `TestPrefsInputValidation_AMissingPrefsPayloadIsRejected`

### Requirement: Kafka consumers run on the SDK loop with a transactional ledger

`notification` SHALL run six consumers of domain events that create notifications, one consumer group each, on the SDK `consume.Consumer`: `listing.events` (group `notification.listing`), `chat.events` (`notification.chat`), `order.events` (`notification.order`), `logistics.events` (`notification.parcel`, DLQ `logistics.events.notification.dlq`), `payment.events` (`notification.payment`, DLQ `payment.events.notification.dlq`) and `referral.events` (`notification.referral`), each with its own DLQ topic. The handler SHALL record `(consumer, event_id)` in `processed_events` with `consume.Dedupe.Seen` inside the same database transaction as the notification and state writes. A redelivered event SHALL create no second notification. A handler error SHALL roll the transaction back, including the ledger row, so the retry creates the notification. A malformed envelope or an empty `event_id` SHALL be sent to the DLQ and its offset committed. The loop SHALL NOT commit past a record that is neither handled nor dead-lettered. Logs SHALL carry the keyed fingerprint `key_fp` and SHALL NOT carry the raw record key.

#### Scenario: A redelivered event notifies once
- **WHEN** the same `ListingChanged`, chat or `OrderShipped` envelope (same `event_id`) is handled twice, including once after a process restart
- **THEN** exactly one notification exists for the recipient
- **VERIFIED BY**: `notification` `internal/events` `TestRedeliveredEventNotifiesOnce_Postgres`

#### Scenario: A failed write rolls the ledger row back
- **WHEN** the notification insert fails once for a chat event and the record is retried
- **THEN** no `processed_events` row exists after the first attempt and exactly one notification exists after the retry
- **VERIFIED BY**: `notification` `internal/events` `TestFailedWriteRollsBackLedgerAndRetryNotifies_Postgres`

#### Scenario: A malformed record goes to the DLQ and the offset advances
- **WHEN** a record whose value is not an `EventEnvelope`, and a record with an empty `event_id`, are consumed
- **THEN** each is produced to the consumer's DLQ topic, its offset is committed, no notification is created, and the next record is handled
- **VERIFIED BY**: `notification` `internal/events` `TestMalformedRecordGoesToDLQAndAdvances`

#### Scenario: A transient failure retries without committing
- **WHEN** the handler fails transiently on its first two attempts for a record
- **THEN** the record is handled on the third attempt and its offset is committed only after that
- **VERIFIED BY**: `notification` `internal/events` `TestTransientFailureRetriesBeforeCommit`

#### Scenario: Logs show the key fingerprint, not the key
- **WHEN** a handler error is logged for a record whose key is a user id `u-1234`
- **THEN** the log line contains a `key_fp` field and does not contain `u-1234`
- **VERIFIED BY**: `notification` `internal/events` `TestConsumerLogsKeyFingerprintNotKey`

#### Scenario: A chat message becomes a notification within 30 seconds
- **WHEN** `app.Run` runs against `testkit.Postgres` and `testkit.Redpanda` and a chat envelope for U1 is produced to `chat.events`
- **THEN** `ListNotifications` for U1 returns one CHAT notification within 30 s
- **VERIFIED BY**: `notification` `internal/app` `TestChatEventBecomesNotificationWithin30s`

#### Scenario: Consumer settings keep their names and defaults
- **WHEN** `Load` runs with none of the topic, DLQ or group variables set
- **THEN** the topics are `listing.events`, `chat.events`, `order.events`, `logistics.events`, `payment.events`, the DLQ topics add `.dlq` except `logistics.events.notification.dlq` and `payment.events.notification.dlq`, and the groups are `notification.listing`, `notification.chat`, `notification.order`, `notification.parcel`, `notification.payment`
- **VERIFIED BY**: `notification` `internal/config` `TestConsumerSettingsDefaults`

#### Scenario: A delivered parcel reaches the inbox
- **WHEN** `app.Run` runs and a `ParcelMoved` of a delivered parcel is produced to `logistics.events`
- **THEN** the buyer has one notice of a delivered parcel and nothing is dead-lettered
- **VERIFIED BY**: `notification` `internal/app` `TestAParcelMoveReachesTheInbox`

#### Scenario: A payout reaches the inbox
- **WHEN** `app.Run` runs and a `PaymentSettled`, an `UndoMoneyChanged` and a `PayoutChanged` of a paid payout are produced to `payment.events`
- **THEN** `ListNotifications` for the seller returns one notice of a paid payout within 30 s, nobody else has one, and nothing is dead-lettered
- **VERIFIED BY**: `contexts/messaging/notification/internal/app/broker_test.go` `TestAPayoutReachesTheInbox`

### Requirement: Notification rules keep their behaviour on the new wiring

The listing, chat, order and parcel consumers SHALL keep producing the notifications specified in `buyer-notifications`, `notification-order-work` and `money-notices`, with all state in Postgres: the price drop and restock baselines in `listing_last_seen`, the low-stock state, and the ledger. A first-seen listing SHALL NOT fire. A recipient who disabled `NOTIFICATION_TYPE_CHAT` or `NOTIFICATION_TYPE_ORDER` SHALL receive no notification of that type, while a notice about money SHALL be stored whatever the preferences say (`money-notices`); listing alerts (price drop, back in stock, low stock) SHALL NOT consult preferences, as today. A chat, order or parcel event SHALL notify only its intended recipients, and an event for user A SHALL NOT create a row for user B.

#### Scenario: A price drop after a restart is still detected
- **WHEN** a listing was seen at 2,000,000, the service restarts, and the price drops to 500,000 for a subscribed user
- **THEN** that user receives one price-drop notification
- **VERIFIED BY**: `notification` `internal/events` `TestPriceDropDetectedAfterRestart`

#### Scenario: A first-seen listing creates nothing
- **WHEN** the first snapshot of a listing arrives with any price and stock
- **THEN** no notification is created and the baseline is stored
- **VERIFIED BY**: `notification` `internal/events` `TestPriceFirstSeen_CreatesNone`

#### Scenario: A disabled notification type is skipped
- **WHEN** the recipient has disabled `NOTIFICATION_TYPE_CHAT` and a chat event for them is handled
- **THEN** no notification is created and the event is recorded as processed
- **VERIFIED BY**: `notification` `internal/events` `TestChat_DisabledPreferenceSkips`

#### Scenario: A disabled order notification type is skipped
- **WHEN** the buyer has disabled `NOTIFICATION_TYPE_ORDER` and an `OrderShipped` event for them is handled
- **THEN** no notification is created and the event is recorded as processed
- **VERIFIED BY**: `notification` `internal/events` `TestOrder_DisabledPreferenceSkips`

#### Scenario: A listing alert ignores preferences
- **WHEN** a user who disabled every notification type is subscribed to a listing whose price then drops
- **THEN** the user receives one price-drop notification, and the same holds for back in stock and low stock
- **VERIFIED BY**: `notification` `internal/events` `TestListingAlertsIgnorePrefs`

#### Scenario: An event for user A never creates a row for user B
- **WHEN** an `OrderShipped` event with buyer "B1" and seller "S1" and a chat event whose recipient is "U1" are handled
- **THEN** access is denied by construction for everyone else: "S1" and every user other than "B1" and "U1" have no notification row, and no row has a `user_id` that is not the event's intended recipient
- **VERIFIED BY**: `notification` `internal/events` `TestEventsNeverCreateRowsForOtherUsers`

#### Scenario: The low-stock state survives a restart
- **WHEN** a listing crosses the low-stock threshold, the service restarts, and the same low level arrives again
- **THEN** the seller has exactly one low-stock notification
- **VERIFIED BY**: `notification` `internal/events` `TestLowStockStateSurvivesRestart`

#### Scenario: Only the buyer of a shipped order is notified
- **WHEN** an `OrderShipped` event with buyer "B1" and seller "S1" is handled
- **THEN** "B1" has one `NOTIFICATION_TYPE_ORDER` notification linking to `/account/orders/<order_id>` and "S1" has none
- **VERIFIED BY**: `notification` `internal/events` `TestOrderShipped_NotifiesBuyer`

#### Scenario: An order event for a different seller notifies nobody else
- **WHEN** an `OrderPlaced` COD event for seller "S1" is handled
- **THEN** seller "S2" and the buyer have no notification, and `notifications` holds no row for any user other than "S1"
- **VERIFIED BY**: `notification` `internal/events` `TestOrderPlacedOtherSellerNotNotified`

### Requirement: Sender names come from the SDK upstream client as a read-only service principal

`UPSTREAM_SHOP_ADDR` and `UPSTREAM_IDENTITY_ADDR` SHALL be set in every ENV. The chat consumer SHALL resolve the sender name through `upstream.NewClient` connections to `shop` (`BatchGetShops`, by owner id) and `identity` (`GetPublicProfiles`), calling as service principal `service-notification` with exactly the scopes `shop.read` and `identity.read`. The pair of lookups SHALL be bounded to 2 s. WHEN there is no shop or no answer, or a lookup of a buyer is failed, late or empty, the name SHALL be empty and the notice SHALL have no `sender_name`. In every case the notification SHALL still be created. The service SHALL NOT start without the resolver and SHALL NOT log a "lookup disabled" state.

#### Scenario: A seller reply names the shop
- **WHEN** the sender is the thread's seller and `shop` returns the name "Nhà Sách An Nhiên"
- **THEN** the chat notification has `sender_name` "Nhà Sách An Nhiên"
- **VERIFIED BY**: `notification` `internal/names` `TestResolve_SellerGetsShopName`

#### Scenario: Lookup failure still notifies
- **WHEN** both upstream calls return an error
- **THEN** the resolver returns an empty name for a seller and for a buyer, and the chat notification of a buyer is created without `sender_name`
- **VERIFIED BY**: `notification` `internal/names` `TestResolve_LookupFailureYieldsNoPersonalName`; `notification` `internal/events` `TestChat_LookupFailureStillNotifies`

#### Scenario: The lookup carries the read-only service principal
- **WHEN** the resolver calls an upstream test server
- **THEN** the incoming metadata has `x-principal-id=service-notification`, `x-principal-type=service` and `x-principal-scopes=shop.read,identity.read`, whatever principal the consumer context had
- **VERIFIED BY**: `notification` `internal/names` `TestResolverSendsReadOnlyServicePrincipal`

#### Scenario: The resolver principal cannot use the per-user RPCs
- **WHEN** a client calls `ListNotifications` and `MarkAsRead` with the exact metadata the resolver sends (`x-principal-type=service`, scopes `shop.read,identity.read`)
- **THEN** both are denied with `PermissionDenied` and no row is read or changed
- **VERIFIED BY**: `notification` `internal/rpc` `TestResolverPrincipalDeniedOnPerUserRPCs`

#### Scenario: A slow upstream is cut at 2 seconds
- **WHEN** `shop` does not answer for 10 s
- **THEN** the resolver returns an empty name within 2.5 s
- **VERIFIED BY**: `notification` `internal/names` `TestResolverBoundedToTwoSeconds`

### Requirement: Back in stock follows seller edits while order stock events keep the level current

The listing consumer SHALL store the last-seen stock of a listing from every `ListingChanged` and every `ListingStockChanged` (for a listing it has not seen before as well), in `listing_last_seen`. A `ListingStockChanged` SHALL NOT fire a back-in-stock alert, whatever its stock transition. A `ListingChanged` SHALL fire one back-in-stock alert per subscriber only when the stored last-seen stock is known and equal to 0 and the event's stock is above 0; the first sight of a listing through `ListingChanged` with no stored level SHALL fire nothing. The low-stock rules SHALL stay as they are.

#### Scenario: A restock after orders sold the listing out alerts
- **GIVEN** a subscriber to back-in-stock for a listing last seen with stock 5 by `ListingChanged`
- **WHEN** `ListingStockChanged` events take its stock to 3 and then 0, and a seller edit then produces `ListingChanged` with stock 10
- **THEN** the subscriber receives exactly one `NOTIFICATION_TYPE_BACK_IN_STOCK` notification and the last-seen stock is 10
- **VERIFIED BY**: `notification` `internal/events` `TestBackInStockFiresAfterOrdersSoldOut`

#### Scenario: A stock event that raises stock never alerts
- **GIVEN** a subscriber and a listing whose last-seen stock is 0
- **WHEN** a `ListingStockChanged` with stock 4 (a cancelled order released units) is consumed
- **THEN** no notification is created and the last-seen stock is 4
- **VERIFIED BY**: `notification` `internal/events` `TestStockEventNeverFiresBackInStock`

#### Scenario: A listing seen first through a stock event keeps a baseline
- **GIVEN** a subscriber and no `listing_last_seen` row for the listing
- **WHEN** a `ListingStockChanged` with stock 0 is consumed and then a `ListingChanged` with stock 6
- **THEN** the subscriber receives one back-in-stock notification
- **VERIFIED BY**: `notification` `internal/events` `TestStockEventCreatesBaselineForUnseenListing`

#### Scenario: An unknown prior level does not fire
- **WHEN** the first event for a listing is a `ListingChanged` with stock 6
- **THEN** no back-in-stock notification is created
- **VERIFIED BY**: `notification` `internal/events` `TestBackInStock_UnknownPrior_DoesNotFire`

#### Scenario: A seller edit that leaves stock at zero does not fire
- **GIVEN** a listing whose last-seen stock is 0 from a stock event
- **WHEN** a `ListingChanged` with a new title and stock 0 is consumed
- **THEN** no notification is created
- **VERIFIED BY**: `notification` `internal/events` `TestBackInStockNotFiredWhenStockStaysZero`

#### Scenario: The baseline survives a restart
- **WHEN** a stock event takes the last-seen stock to 0, the service restarts, and a `ListingChanged` with stock 5 arrives
- **THEN** the alert fires once
- **VERIFIED BY**: `notification` `internal/events` `TestRestockDetectedAfterRestart`

#### Scenario: Only the listing's own subscribers are notified
- **GIVEN** user A subscribed to back-in-stock on listing L1 and user B on listing L2
- **WHEN** a `ListingChanged` takes L1 from stock 0 to 5
- **THEN** A receives one notification and B receives none
- **VERIFIED BY**: `notification` `internal/events` `TestBackInStockNotifiesOnlySubscribersOfThatListing`

#### Scenario: A stock event without a listing id is parked
- **WHEN** a `ListingStockChanged` with an empty `listing_id` is consumed
- **THEN** the record goes to the DLQ without retry and no row changes
- **VERIFIED BY**: `notification` `internal/events` `TestStockEventMissingListingIdIsPermanent`

#### Scenario: Back in stock after orders sold the listing out
- **GIVEN** a buyer subscribed to back-in-stock on a listing that the seller sold out through orders
- **WHEN** the seller restocks the listing through the gateway
- **THEN** within 30 seconds the buyer's `ListNotifications` holds one back-in-stock notification
- **VERIFIED BY**: e2e/tests/e2e/features/notification/alerts.feature::Back in stock after orders sold the listing out

### Requirement: The unread total counts unread notifications only

`ListNotifications.total_unread` SHALL be the number of the calling user's notifications with `is_read` false, independent of the page requested, and SHALL equal `GetUnreadCount` for that user and the same audience at the same moment (`notice-audience`).

#### Scenario: Read rows are not counted
- **GIVEN** user U1 has 5 notifications of which 3 are read
- **WHEN** U1 calls `ListNotifications`
- **THEN** `total_unread` is 2 and it is the same for page 2
- **VERIFIED BY**: `notification` `internal/rpc` `TestListNotificationsTotalUnreadCountsUnreadOnly`

#### Scenario: Marking read lowers the total
- **WHEN** U1 marks one unread notification read and lists again
- **THEN** `total_unread` is 1
- **VERIFIED BY**: `notification` `internal/rpc` `TestListNotificationsTotalUnreadFollowsMarkAsRead`

#### Scenario: A user with no unread rows reads zero and another user's rows are not counted
- **GIVEN** U1 has only read notifications and U2 has 4 unread
- **WHEN** U1 calls `ListNotifications`
- **THEN** `total_unread` is 0
- **VERIFIED BY**: `notification` `internal/rpc` `TestListNotificationsTotalUnreadIsPerUser`

#### Scenario: An anonymous caller is unauthenticated
- **WHEN** an anonymous caller calls `ListNotifications`
- **THEN** the call fails `Unauthenticated`
- **VERIFIED BY**: `notification` `internal/rpc` `TestListNotificationsAnonymousUnauthenticated`

### Requirement: Notification and alert ids carry a full UUID

A notification SHALL get the id `noti_` followed by a full 36-character UUID and an alert subscription the id `alert_` followed by a full 36-character UUID (41 and 42 characters, inside the 64-character column). An id supplied by the caller of the store SHALL be kept.

#### Scenario: A created notification has a full UUID id
- **WHEN** the consumer creates a notification
- **THEN** its id matches `^noti_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`
- **VERIFIED BY**: `notification` `internal/store` `TestCreateNotificationIdIsFullUUID`

#### Scenario: A subscription has a full UUID id
- **WHEN** a user subscribes to an alert
- **THEN** the subscription id matches `^alert_` followed by a full UUID
- **VERIFIED BY**: `notification` `internal/store` `TestCreateAlertIdIsFullUUID`

#### Scenario: A large fan-out creates distinct ids
- **WHEN** a listing event fans out to 2000 subscribers
- **THEN** 2000 notifications exist with 2000 distinct ids and the event is applied once
- **VERIFIED BY**: `notification` `internal/events` `TestFanOutToManySubscribersCreatesDistinctIds_Postgres`

#### Scenario: A caller-supplied id is kept
- **WHEN** the store creates a notification whose `id` is `noti_fixed`
- **THEN** the stored id is `noti_fixed`
- **VERIFIED BY**: `notification` `internal/store` `TestCreateNotificationKeepsSuppliedId`

#### Scenario: A colliding supplied id is refused and overwrites nothing
- **GIVEN** a stored notification with id `noti_fixed`
- **WHEN** the store creates another notification with the same id
- **THEN** the call fails with a unique violation and the first row is unchanged
- **VERIFIED BY**: `notification` `internal/store` `TestCreateNotificationDuplicateIdRefused`

### Requirement: notification is a unit of the root module and follows the Go service layout

`contexts/messaging/notification` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). The root `Makefile` SHALL run its gate with `UNIT=contexts/messaging/notification` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. `cmd/server/main.go` SHALL only create the signal context, call `config.Load` and `app.Run`, and exit non-zero on error. The packages `internal/bootstrap`, `internal/grpcserver`, `internal/interceptor`, `internal/handler`, `internal/repository`, `internal/service`, `internal/consumer` and `internal/upstream` SHALL NOT exist.

#### Scenario: The Makefile reuses the shared targets
- **WHEN** the files of `notification` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: `notification` `internal/app` `TestMakefileIncludesSharedGoServiceMk`

### Requirement: Account mails are delivered by a consumer group of their own

`notification` SHALL consume `identity.events` in the group `KAFKA_ACCOUNT_MAIL_CONSUMER_GROUP` (default `notification.account-mail`) with the dead-letter topic `identity.events.notification-mail.dlq`, apart from the erasure group. For an `AccountMailRequested` event it SHALL call `AccountMailService.IssueAccountMail` on `UPSTREAM_IDENTITY_ADDR` as `service-notification` with the scope `identity.mail` only, within 2 s, render the Vietnamese text of the purpose and hand it to the mail sender. It SHALL ignore every other event type, acknowledge a mail that `identity` calls not deliverable (`FAILED_PRECONDITION`) without sending, dead-letter a malformed event at once, and retry any other failure within the retry budget. The link SHALL be `BUYER_APP_URL` plus `/verify-email#token=<token>` for `VERIFY_EMAIL` and plus `/reset-password#token=<token>` for `RESET_PASSWORD`. No text SHALL contain user-supplied text. The verification text SHALL say that only the latest mail works, and the reset text that the link works once, that the latest mail is the one to use and that the new password signs out every device. Logs, errors and dead-letter records SHALL contain the mail id and neither the address nor the token.

#### Scenario: Account email: A mail request becomes one mail with a link
- **WHEN** the service runs against Postgres, Redpanda and an `identity` server and an `AccountMailRequested` event is produced
- **THEN** one mock mail for the user exists within 30 s, addressed to the address that `identity` returned, with the link `/verify-email#token=` and the token
- **VERIFIED BY**: `contexts/messaging/notification/internal/app/account_mail_test.go` `TestAccountMailRequestBecomesOneMail`

#### Scenario: Account email: An unreachable identity service is retried
- **WHEN** `IssueAccountMail` fails with `UNAVAILABLE` and then succeeds
- **THEN** the first attempt returns a retryable error and sends no mail, and the second sends one
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/account_mail_test.go` `TestAccountMailIdentityDownIsRetried`

#### Scenario: Account email: A mail that is not deliverable is acknowledged without a mail
- **WHEN** `IssueAccountMail` answers `FAILED_PRECONDITION`
- **THEN** the record is acknowledged, no mail is sent and nothing is dead-lettered
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/account_mail_test.go` `TestAccountMailNotDeliverableIsAcknowledged`

#### Scenario: Account email: A malformed mail request is dead-lettered
- **WHEN** a record is not an envelope, has a broken payload, has an empty `mail_id`, or `identity` returns a purpose without a template
- **THEN** the handler returns a permanent error and sends no mail
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/account_mail_test.go` `TestAccountMailMalformedIsPermanent`

#### Scenario: Account email: Other identity events are ignored by the mail consumer
- **WHEN** `UserRegistered`, `UserErased`, `SessionRevoked` and an unknown event type are consumed
- **THEN** each is acknowledged and `identity` is not called
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/account_mail_test.go` `TestAccountMailIgnoresOtherEvents`

#### Scenario: Account email: Erasure keeps moving while mail fails
- **WHEN** `identity` is down, a mail request is on the topic and a `UserErased` event follows it
- **THEN** the user's rows are deleted within 20 s, before the mail request is given up
- **VERIFIED BY**: `contexts/messaging/notification/internal/app/account_mail_test.go` `TestErasureKeepsMovingWhileMailFails`

#### Scenario: Account email: The call-back carries the mail scope only
- **WHEN** the consumer calls `identity`
- **THEN** the metadata has the id `service-notification`, the type `service` and exactly the scope `identity.mail`, and a call without an answer ends within 2.5 s
- **VERIFIED BY**: `contexts/messaging/notification/internal/mail/issuer_test.go` `TestIssuerSendsTheMailScopeOnly`, `contexts/messaging/notification/internal/mail/issuer_test.go` `TestIssuerIsBounded`

#### Scenario: Account email: The verification text holds the link and no user-supplied text
- **WHEN** the verification mail is rendered
- **THEN** it has a Vietnamese subject, the link with the token in the fragment, the expiry in Vietnam time and the note about the latest mail, and it does not contain the address or a user name
- **VERIFIED BY**: `contexts/messaging/notification/internal/mail/template_test.go` `TestVerifyEmailTemplate`

#### Scenario: Account email: Failures name the mail id and not the address or the token
- **WHEN** the sender fails after `identity` returned an address and a token
- **THEN** the error and every log line contain the mail id and contain neither the address nor the token
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/account_mail_test.go` `TestAccountMailFailureLeaksNothing`

#### Scenario: Password reset: The reset text holds the link and no user-supplied text
- **WHEN** a reset mail is rendered
- **THEN** it has a Vietnamese subject, the link of the reset page with the token in the fragment, the expiry in Vietnam time and the notes about the single use, the latest mail, the sign-out and an unwanted mail, and it does not contain the address or a user name
- **VERIFIED BY**: `contexts/messaging/notification/internal/mail/template_test.go` `TestResetPasswordTemplate`

### Requirement: Mail goes to a mock table until a real sender exists

`MOCK_DATA=mail` SHALL select a sender that writes the mail to the table `mock_mails`. Without it the service SHALL have no live sender: a mail SHALL fail with a permanent error and be dead-lettered. A strict ENV SHALL refuse `MOCK_DATA`. The service SHALL delete `mock_mails` rows older than 24 hours at start and every hour. `BUYER_APP_URL` (default `http://localhost:3000`) SHALL be an absolute http or https address without a query or fragment, and https in a strict ENV.

#### Scenario: Account email: The mock sender stores the mail
- **WHEN** `MOCK_DATA=mail` is set and a mail is sent
- **THEN** one `mock_mails` row has the user id, the address, the subject, the body and the time
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/mock_mails_pg_test.go` `TestMockMailsStoreAndPurge`, `contexts/messaging/notification/internal/mail/sender_test.go` `TestSelectSender`

#### Scenario: Account email: Without the mock a mail is dead-lettered
- **WHEN** `MOCK_DATA` is empty and a mail is requested
- **THEN** the sender returns a permanent error that does not contain the address, and no row is written
- **VERIFIED BY**: `contexts/messaging/notification/internal/mail/sender_test.go` `TestSelectSender`, `contexts/messaging/notification/internal/events/account_mail_test.go` `TestAccountMailWithoutASenderIsPermanent`

#### Scenario: Account email: The mock is refused in a strict ENV
- **WHEN** the settings are loaded with `ENV=staging` and `MOCK_DATA=mail`, and with an unknown adapter name in a local ENV
- **THEN** the first load fails and names `MOCK_DATA`, and the second fails at boot and names the adapter
- **VERIFIED BY**: `contexts/messaging/notification/internal/config/config_test.go` `TestMockMailIsRefusedInStrictEnv`, `contexts/messaging/notification/internal/app/account_mail_test.go` `TestUnknownMockAdapterFailsBoot`

#### Scenario: Account email: Mock mails older than 24 hours are deleted
- **WHEN** the purge runs over a mail of 25 hours and a mail of 23 hours
- **THEN** the older one is gone and the younger one is not
- **VERIFIED BY**: `contexts/messaging/notification/internal/store/mock_mails_pg_test.go` `TestMockMailsStoreAndPurge`

#### Scenario: Account email: An invalid buyer address fails load
- **WHEN** `BUYER_APP_URL` is relative, has a query or a fragment, or is http in a strict ENV
- **THEN** `Load` returns an error that names `BUYER_APP_URL`
- **VERIFIED BY**: `contexts/messaging/notification/internal/config/config_test.go` `TestBuyerAppURLRules`

### Requirement: A seller is told about each moderation decision once

For a `ListingChanged` with status `PUBLISHED`, `REJECTED` or `BANNED` whose `moderation.decided_at` is newer than the stored one of
that listing, `notification` SHALL store that time in `listing_decision_seen` and SHALL create one `SYSTEM` notification for
`seller_id`, in the same transaction, with a link to `/seller/<listing id>/edit`. The notice SHALL have the code of the decision and the params `listing_id` and `listing_title`, and for a rejection or a ban `moderation_reason` as the typed `moderation.reason` of the event; the deprecated text `reason_code` SHALL NOT be read. A decision
with the reason `MODERATION_REASON_SELLER_ENFORCEMENT` SHALL be stored and SHALL NOT create a notification. Any other change of the listing SHALL NOT
create one. A decision without a `seller_id` SHALL be neither stored nor told. Notification preferences SHALL NOT be read, as for the low-stock notice. The stored time SHALL be deleted with the listing.

#### Scenario: Moderation: A banned listing sends its seller one notice
- **WHEN** an admin bans a listing with a reason
- **THEN** the seller has exactly one `SYSTEM` notification with the reason and a link to `/seller/<listing id>/edit`
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/listing_moderation.feature` `Moderation: A banned listing sends its seller one notice`; `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestEachDecisionSendsTheSellerOneNotice`

#### Scenario: Decision notice: Approval, rejection and ban have their own text
- **WHEN** a `ListingChanged` with status `PUBLISHED`, `REJECTED` or `BANNED` and a first `decided_at` is consumed, for every value of `ModerationReason`
- **THEN** the seller gets the code of that decision, and a rejection or a ban carries the reason of the event, also an unspecified or unknown one
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestEachDecisionSendsTheSellerOneNotice`

#### Scenario: Decision notice: The same decision is told once
- **WHEN** the event of a ban is delivered twice, comes again under another event id, comes again with a new price, and an older decision comes late
- **THEN** the seller has exactly one notice
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestADecisionIsToldOnce`

#### Scenario: Decision notice: Every newer decision is told
- **WHEN** a listing is rejected, edited, approved, edited and banned
- **THEN** the seller has three notices, in that order, and none for the edits
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestEveryNewerDecisionIsTold`

#### Scenario: Decision notice: A change without a decision sends nothing
- **WHEN** a listing is published without a moderation, held and released with its seller, or decided with the reason `MODERATION_REASON_SELLER_ENFORCEMENT`
- **THEN** no notification is created
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestChangesWithoutADecisionSendNoNotice`

#### Scenario: Decision notice: A decision without a seller is not seen
- **WHEN** the event of a ban has no `seller_id`
- **THEN** no notification is created and no row of `listing_decision_seen` is stored
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestADecisionWithoutASellerIsNotSeen`

#### Scenario: Decision notice: A hold after a decision repeats nothing
- **WHEN** an approved listing is held with its seller and then released
- **THEN** the seller still has the one notice of the approval
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestAHoldAfterADecisionRepeatsNothing`

#### Scenario: Decision notice: A deleted listing drops its seen decision
- **WHEN** the listing of a told decision is deleted
- **THEN** no row of `listing_decision_seen` is left for it and no notification is added
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestADeletedListingDropsItsSeenDecision`

#### Scenario: Decision notice: A failed notice is sent on redelivery
- **WHEN** storing the notification fails and the event is delivered again
- **THEN** the first delivery leaves no seen decision and the second creates exactly one notice
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestAFailedNoticeIsSentOnRedelivery`

#### Scenario: Decision notice: The events of listing are understood
- **WHEN** each `ListingChanged` of the event file that `listing` proves it sends is consumed
- **THEN** only the approved, the rejected and the banned listing create a notice, one each
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/listing_decision_test.go` `TestOnlyDecisionsOfTheSharedListingEventsSendANotice`

### Requirement: notification boots on the real database and broker or fails, and never migrates

`app.Run` SHALL open Postgres with `postgres.Open`, register the `postgres` health checker and start the server and consumers; it SHALL NOT run migrations at boot. An unreachable database SHALL make `app.Run` return an error in every `ENV`, with already opened resources closed. The service SHALL NOT start with a nil pool, SHALL NOT use an in-memory repository, deduper or state store outside tests, and SHALL return no `Unimplemented` for the alert or preferences RPCs. A consumer that stops with an error SHALL stop the process with that error.

#### Scenario: An unreachable database fails boot
- **WHEN** `app.Run` starts with `ENV=local` and a `DATABASE_URL` pointing at a closed port
- **THEN** it returns an error within 10 s and the gRPC port is never listening
- **VERIFIED BY**: `notification` `internal/app` `TestRunFailsWhenDatabaseUnreachable`

#### Scenario: Boot never migrates
- **WHEN** `app.Run` starts against an empty Postgres (`testkit.EmptyDB`)
- **THEN** no table is created by `app.Run` and `schema_migrations` is empty
- **VERIFIED BY**: `notification` `internal/app` `TestRunDoesNotMigrate`

#### Scenario: Migrate then boot serves every RPC
- **WHEN** `app.Run` starts on a migrated database (`testkit.MigratedDB`) with a Redpanda broker from `testkit.Redpanda`
- **THEN** the tables `notifications`, `alert_subscriptions`, `notification_prefs`, `processed_events` and `listing_last_seen` exist and `SubscribeAlert`, `GetNotificationPrefs` and `ListNotifications` with a user principal return `OK`
- **VERIFIED BY**: `notification` `internal/app` `TestMigrateThenRunServesAllRPCs`

#### Scenario: A consumer failure stops the process
- **WHEN** one consumer component returns an error while the server runs
- **THEN** `app.Run` returns that error and the health service reports NOT_SERVING on the overall name
- **VERIFIED BY**: `notification` `internal/app` `TestConsumerErrorStopsRun`

#### Scenario: Postgres open is bounded and fails fast
- **WHEN** `postgres.Open` is given an address that accepts no connection (the SDK ping bound is 5 s)
- **THEN** `app.Run` returns the wrapped `ping database` error within 10 s; the 5 s bound itself is inherited from the SDK and tested there
- **VERIFIED BY**: `notification` `internal/app` `TestRunFailsWhenDatabaseUnreachable`

#### Scenario: Docker-backed tests never skip
- **WHEN** the suite runs with `GO_SDK_REQUIRE_DOCKER=1` and Docker is unavailable
- **THEN** the Docker-backed tests (`testkit.Postgres`, `testkit.Redpanda`) fail instead of skipping, and `make check` exits non-zero
- **VERIFIED BY**: `notification` `internal/app` `TestDockerRequiredNeverSkips`

#### Scenario: Production wiring has no in-memory fallback
- **WHEN** the non-test Go sources of `cmd/` and `internal/` are scanned
- **THEN** none contains `InMemory`, `Noop`, `mock mode`, `lookup disabled` or `RequireDurableStorage`
- **VERIFIED BY**: `notification` `internal/app` `TestNoRuntimeFallbacksInSource`
