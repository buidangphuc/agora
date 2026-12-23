## MODIFIED Requirements

### Requirement: The service publishes through the outbox and runs consumers and the sweeper under the lifecycle

`internal/app.Run` SHALL, after the Postgres pool opens, start under `lifecycle.Run` the go-sdk outbox relayer over `referral_outbox_events` (`OUTBOX_POLL_INTERVAL`, `OUTBOX_BATCH_SIZE`, `OUTBOX_CLAIM_LOCK`), a `kafkax` consumer per source topic (`identity.events`, `order.events`) with its own group and dead-letter topic, and the reward sweeper, and SHALL stop all of them on shutdown. Running calls SHALL keep the whole `SHUTDOWN_GRACE`; the workers and then the closers SHALL each get 2 s more, so the closers never run while a call is served. The service SHALL return an error from `app.Run` before opening the gRPC listener when the broker cannot be configured, SHALL NOT offer an in-memory or no-op substitute for Kafka or the outbox, and SHALL write `referral.events` only through the outbox in the same transaction as the state change. Logs of consumers, relayer and sweeper SHALL carry only `principal_fp` / `key_fp` fingerprints and SHALL NOT contain a raw user id, referral code or order id.

#### Scenario: An outbox row is published to referral.events
- **WHEN** a `ReferralAttributed` outbox row is committed
- **THEN** within 5 seconds a record with envelope type `platform.referral.v1.ReferralAttributed` and key equal to the referee id is on `referral.events` and the row is marked published
- **VERIFIED BY**: `contexts/growth/referral/internal/events` `TestRelayerPublishesReferralEvents`

#### Scenario: Shutdown stops consumers and the sweeper
- **WHEN** the context passed to `app.Run` is cancelled with `SHUTDOWN_GRACE=2s`
- **THEN** `app.Run` returns within 3 seconds and no consumer or sweeper goroutine remains
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestShutdownStopsWorkers`

#### Scenario: An unreachable broker does not lose events
- **WHEN** Kafka is unreachable while a referral is attributed
- **THEN** the outbox row stays unpublished, the referral row exists, and the row is published once Kafka is back
- **VERIFIED BY**: `contexts/growth/referral/internal/events` `TestOutboxSurvivesBrokerOutage`

#### Scenario: Logs carry no raw ids or codes
- **WHEN** a signup is attributed, an order qualifies a reward and the sweeper releases it, with log capture on
- **THEN** the captured logs contain none of the user ids, the referral code or the order id, and contain `principal_fp` or `key_fp` fields
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestLogsContainNoRawIdentifiers`

#### Scenario: The deploy files carry the Kafka and referral settings
- **WHEN** the `referral` service in `docker-compose.services.yaml` and `platform-gitops/services/referral.yaml` are read
- **THEN** compose sets `KAFKA_BROKERS`, any topic either file sets equals the code default, compose lists `redpanda-init` in `depends_on` and creates `referral.events` and both referral DLQ topics, and no file contains a removed `*_ENABLED` flag
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestDeployFilesCarryKafkaSettings`

#### Scenario: Invite attribution works end to end through the chain
- **WHEN** a visitor registers through the gateway with `referral_code` of `alice`, and then completes a first order
- **THEN** `ReferralAttributed` is observed on `referral.events` within 10 seconds of registering, and `alice`'s `GetMyReferral` shows `pending_xu` 10000 after the order completes
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/referral/referral_reward.feature` scenario "Invite attribution works end to end through the chain"

#### Scenario: A running call keeps the whole shutdown grace
- **WHEN** the service is stopped with `SHUTDOWN_GRACE=5s` while a call waits for a lock, and the lock is released 4.6 s later
- **THEN** the call succeeds and `app.Run` returns nil
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestShutdownLeavesTheWholeGraceToRunningCalls`
