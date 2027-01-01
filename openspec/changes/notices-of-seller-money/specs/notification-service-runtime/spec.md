## MODIFIED Requirements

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
