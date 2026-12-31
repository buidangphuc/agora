## MODIFIED Requirements

### Requirement: The payment consumer runs on the SDK consume loop

The `payment.events` consumer SHALL run on `consume.Consumer` with `kafkax.NewConsumerClient`, group `ORDER_PAYMENT_CONSUMER_GROUP` and DLQ topic `PAYMENT_EVENTS_DLQ_TOPIC`. A `PaymentSettled` event SHALL move the order to PAID once; a redelivered event id SHALL be a no-op through `consume.Dedupe` over `processed_events`, recorded after the effect. An `UndoMoneyChanged` event SHALL be applied to its undo (`undo-follow-up`); its version is the mark, so it SHALL NOT be recorded in `processed_events`. Every other type SHALL be acknowledged. The consumer SHALL be built with `RetryBudget` 25 seconds and `MaxPollRecords` 1 and no `MaxAttempts`. A transient error SHALL be retried until the budget of 25 seconds, counted from the first failure of the record, is spent and then parked on the DLQ with the original key. An error wrapping `ErrPermanent` SHALL be parked at once. Log records about a consumed record SHALL carry `key_fp` and SHALL NOT carry the raw key.

#### Scenario: A settled payment moves the order to PAID once
- **WHEN** the same `PaymentSettled` event is delivered twice for a PENDING order
- **THEN** the order reads PAID, exactly one `OrderPaidEvent` outbox row exists and exactly one `processed_events` row exists for consumer `order.payment`
- **VERIFIED BY**: `order` `internal/events` `TestPaymentRedeliveryAppliesOnce`

#### Scenario: A transient failure is retried and then parked
- **WHEN** the order store fails with a transport error on every attempt for one record keyed "order-77" and the consumer is built with a retry budget of 300 ms
- **THEN** the handler runs at least twice before the record is parked, the DLQ topic `payment.events.dlq` receives one record with key bytes "order-77", and the offset is committed once
- **VERIFIED BY**: `order` `internal/events` `TestPaymentTransientFailureParksWithinTheRetryBudget`

#### Scenario: A poison record is parked at once
- **WHEN** a record whose value is not a valid envelope reaches the consumer
- **THEN** the handler runs once and the DLQ receives the record unchanged
- **VERIFIED BY**: `order` `internal/events` `TestPaymentPoisonRecordParkedAtOnce`

#### Scenario: The offset is not committed when the DLQ write fails (payment)
- **WHEN** a payment record fails permanently and the DLQ producer returns an error
- **THEN** the offset of that record is not committed and the same record is delivered again
- **VERIFIED BY**: `order` `internal/events` `TestPaymentNoCommitWhenDLQFails`

#### Scenario: Consumer logs carry a key fingerprint and not the key
- **WHEN** a record keyed "order-77" fails its handler and is parked
- **THEN** every log record about it has attribute `key_fp` of 12 hex characters and no log attribute or message contains "order-77"
- **VERIFIED BY**: `order` `internal/events` `TestPaymentConsumerLogsKeyFingerprintOnly`

#### Scenario: The same event id is independent per consumer
- **WHEN** event id "e-1" is recorded for consumer `order.payment` and then checked for consumer `order.dispute`
- **THEN** the second check reports not processed
- **VERIFIED BY**: `order` `internal/store` `TestProcessedEventsKeyIsPerConsumer`

#### Scenario: Group ids and DLQ names are unchanged by default
- **WHEN** `config.Load()` runs with `ENV=local` and no consumer keys set
- **THEN** the payment group is `order.payment`, the payment DLQ is `payment.events.dlq`, the dispute group is `order.dispute` and the dispute DLQ is `engagement.events.order.dlq`
- **VERIFIED BY**: `order` `internal/config` `TestKafkaEngagementConsumerSettings`
