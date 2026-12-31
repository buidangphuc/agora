## MODIFIED Requirements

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

### Requirement: Kafka consumers run on the SDK loop with a transactional ledger

`notification` SHALL run five consumers of domain events that create notifications, one consumer group each, on the SDK `consume.Consumer`: `listing.events` (group `notification.listing`), `chat.events` (`notification.chat`), `order.events` (`notification.order`), `logistics.events` (`notification.parcel`, DLQ `logistics.events.notification.dlq`) and `referral.events` (`notification.referral`), each with its own DLQ topic. The handler SHALL record `(consumer, event_id)` in `processed_events` with `consume.Dedupe.Seen` inside the same database transaction as the notification and state writes. A redelivered event SHALL create no second notification. A handler error SHALL roll the transaction back, including the ledger row, so the retry creates the notification. A malformed envelope or an empty `event_id` SHALL be sent to the DLQ and its offset committed. The loop SHALL NOT commit past a record that is neither handled nor dead-lettered. Logs SHALL carry the keyed fingerprint `key_fp` and SHALL NOT carry the raw record key.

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
- **THEN** the topics are `listing.events`, `chat.events`, `order.events`, `logistics.events`, the DLQ topics add `.dlq` except `logistics.events.notification.dlq`, and the groups are `notification.listing`, `notification.chat`, `notification.order`, `notification.parcel`
- **VERIFIED BY**: `notification` `internal/config` `TestConsumerSettingsDefaults`

#### Scenario: A delivered parcel reaches the inbox
- **WHEN** `app.Run` runs and a `ParcelMoved` of a delivered parcel is produced to `logistics.events`
- **THEN** the buyer has one notice of a delivered parcel and nothing is dead-lettered
- **VERIFIED BY**: `notification` `internal/app` `TestAParcelMoveReachesTheInbox`

### Requirement: Notification rules keep their behaviour on the new wiring

The listing, chat, order and parcel consumers SHALL keep producing the notifications specified in `buyer-notifications` and `notification-order-work`, with all state in Postgres: the price drop and restock baselines in `listing_last_seen`, the low-stock state, and the ledger. A first-seen listing SHALL NOT fire. A recipient who disabled `NOTIFICATION_TYPE_CHAT` or `NOTIFICATION_TYPE_ORDER` SHALL receive no chat or order notification; listing alerts (price drop, back in stock, low stock) SHALL NOT consult preferences, as today. A chat, order or parcel event SHALL notify only its intended recipients, and an event for user A SHALL NOT create a row for user B.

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
