## MODIFIED Requirements

### Requirement: Idempotent delivery
The relay SHALL claim each `order_id` in the durable ledger before it sends, SHALL send only when its own claim insert created the row, SHALL mark the row `sent` after a 2xx and SHALL NOT send for an `order_id` that already has an unexpired ledger row in any state (`claimed` or `sent`). A claim that has no definite outcome (a crash, or a ledger failure after the 2xx) SHALL NOT be sent again, so each order is sent at most once. A definite send failure (a 4xx other than 429, or retries exhausted, both of which dead-letter the record) SHALL delete the claim before the record is committed, so that replaying the dead-letter record can send. The ledger SHALL be written before the Kafka offset is committed.

#### Scenario: Kafka redelivery
- **WHEN** the same `OrderPaidEvent` for `o1` is delivered 3 times
- **THEN** the GA4 mock receives exactly 1 request for `o1`
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestHandleRedeliveryIsIdempotent`

#### Scenario: Restart after send
- **WHEN** the relay restarts after sending `o1` but before the offset commit, and `o1` is redelivered
- **THEN** no second request for `o1` is sent
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestRelay_RestartAfterSend`

#### Scenario: Concurrent duplicates
- **WHEN** two `OrderPaidEvent` records for `o1` are processed concurrently
- **THEN** the GA4 mock receives exactly 1 request for `o1`
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestRelay_ConcurrentDuplicates`

#### Scenario: Failed send is not recorded as sent
- **WHEN** the send for `o3` fails permanently and `o3` is redelivered after the GA4 mock recovers
- **THEN** the ledger holds no row for `o3` after the failure, and the redelivery sends exactly 1 request for `o3`
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestRelay_FailedSendNotRecordedAsSent`

#### Scenario: The claim is written before the send
- **WHEN** an `OrderPaidEvent` for `o5` is handled and the GA4 mock inspects the ledger while it handles the request
- **THEN** the ledger already holds a `claimed` row for `o5` during the request and a `sent` row after the 2xx
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestRelayClaimsBeforeSending`

#### Scenario: A ledger failure after the 2xx does not send twice
- **WHEN** the GA4 mock answers 204 for `o6`, marking `o6` as `sent` fails, and `o6` is redelivered 3 times
- **THEN** the GA4 mock receives exactly 1 request for `o6`, and the ledger row of `o6` is still `claimed`
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestRelayMarkSentFailureNeverResends`

#### Scenario: An order already in the ledger is never sent
- **WHEN** an `OrderPaidEvent` for `o7` arrives and the ledger already holds a `claimed` row for `o7`, then again with a `sent` row
- **THEN** the GA4 mock receives 0 requests both times, the offset is committed and `ga4_relay_skipped_total{reason="claimed"}` increases by 1 for the first only
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestRelaySkipsOrderAlreadyInLedger`

#### Scenario: A claim failure sends nothing
- **WHEN** the ledger claim for `o8` fails
- **THEN** the GA4 mock receives 0 requests for `o8`, the record is retried within the store retry budget, and a later successful claim sends exactly 1 request
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestRelayClaimFailureSendsNothing`

#### Scenario: A dead-letter replay sends after a definite failure
- **WHEN** the GA4 mock returns 400 for `o9`, the record is dead-lettered, the mock recovers and the dead-letter record is replayed
- **THEN** the claim of the first attempt was deleted before the record was committed and the replay sends exactly 1 request for `o9`
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestRelayDeadLetterReplaySendsAfterDefiniteFailure`

### Requirement: Delivery retries and store-outage retry budget
The relay SHALL make at most 5 attempts in total (1 initial + 4 retries) for network errors, HTTP 5xx and 429, with exponential backoff (base 1 s, factor 2, cap 30 s), SHALL NOT retry other 4xx, SHALL NOT mark the ledger entry `sent` until a 2xx is returned (the claim row written before the send stays `claimed` until then and is deleted on a definite failure), and WHEN a ledger or mapping-store call keeps failing for the consumer retry budget of 25 s counted from the first failure of a record (`RetryBudget` 25 s, no `MaxAttempts`), THE SYSTEM SHALL dead-letter that record to `GA4_RELAY_DLQ_TOPIC` and count each failed attempt in `ga4_relay_failed_total{reason="store"}`, so a purchase or client-id mapping lost to a warehouse outage is recoverable by replaying the dead-letter topic. Because `Client.Send` blocks up to 40 s on one record (5 attempts of at most 5 s each plus the gaps 1, 2, 4 and 8 s) and the SDK blocks group rebalances while a poll is handled, the relay consumer SHALL set `MaxPollRecords` to 1 so that `MaxPollRecords x 40 s` stays under the 60 s group rebalance timeout, and because a ledger or mapping-store outage costs one record the first call of at most 5 s, the 25 s budget and the last call of at most 5 s, 35 s, it stays under the same timeout. The 5 delivery attempts of `Client.Send` are unchanged.

#### Scenario: Transient failure then success
- **WHEN** the GA4 mock returns 503 twice then 204 for `o1`
- **THEN** exactly 3 requests are made and `Client.Send` returns nil
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestClient_TransientFailureThenSuccess`

#### Scenario: Permanent client error is not retried
- **WHEN** the GA4 mock returns 400 (or any 4xx other than 429, e.g. 403) for `o1`
- **THEN** exactly 1 request is made, `ga4_relay_failed_total{reason="4xx"}` increments by 1, the record goes to the relay DLQ `analytics.ga4-relay.dlq`, the claim of `o1` is deleted and the offset is committed with no ledger row for `o1`
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestClient_PermanentClientErrorNotRetried`
- **VERIFIED BY**: team-analytics `internal/app` `TestRejectedOrderIsDeadLetteredAndNextOrderSent`

#### Scenario: Rate limited is retried
- **WHEN** the GA4 mock returns 429 once then 204 for `o1`
- **THEN** exactly 2 requests are made, the second after at least 1 s, and the ledger contains `o1` as `sent`
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestClient_RateLimitedIsRetried`

#### Scenario: Server error backoff schedule
- **WHEN** the GA4 mock returns 500 for every attempt for `o1`
- **THEN** exactly 5 requests are made with gaps of at least 1 s, 2 s, 4 s and 8 s, and none exceeds 30 s
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestClient_ServerErrorBackoffSchedule`

#### Scenario: Retries exhausted
- **WHEN** the GA4 mock returns 503 for all 5 attempts (1 initial + 4 retries) for `o1`
- **THEN** `ga4_relay_failed_total{reason="exhausted"}` increments by 1, the claim of `o1` is deleted, the record goes to the relay DLQ topic and consumption continues with the next record
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestClient_RetriesExhausted`
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestHandleExhaustedRetriesIsPermanent`

#### Scenario: Request timeout boundary
- **WHEN** the GA4 mock does not answer within 5 seconds
- **THEN** the attempt is counted as a network error and retried
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestClient_TimeoutCountedAsNetworkErrorAndRetried_RequestTimeoutBoundary`

#### Scenario: A GA4 outage does not exceed the rebalance timeout
- **WHEN** the relay consumer options are built from the default settings
- **THEN** `MaxPollRecords` is 1, `MaxPollRecords x (5 x RequestTimeout + 1 s + 2 s + 4 s + 8 s)` is 40 s, strictly under the 60 s group rebalance timeout, and a store outage on one record, `MaxPollRecords x (RetryBudget + 2 x 5 s)` with `RetryBudget` 25 s, is 35 s, under the same timeout
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestRelayConsumerOptionsFitRebalanceBudget`

#### Scenario: A store outage beyond the retry budget is dead-lettered and counted
- **WHEN** an `OrderPaidEvent` for `o4` is produced to `order.events` on a Redpanda broker while every ledger claim fails
- **THEN** the record appears on `analytics.ga4-relay.dlq` within 30 s with its original key and the SDK `dlq-*` headers, `ga4_relay_failed_total{reason="store"}` increases by at least 2 within a 500 ms retry budget, the GA4 stub receives 0 requests, and after the ledger recovers replaying that dead-letter record sends exactly 1 request for `o4`
- **VERIFIED BY**: team-analytics `internal/app` `TestStoreOutageIsDeadLetteredWithinTheRetryBudgetAndReplaySends`

## ADDED Requirements

### Requirement: A stuck claim is counted and logged

A ledger row in state `claimed` older than 5 minutes SHALL be a stuck claim (one record blocks at most 40 s plus the 25 s budget, so a longer claim has no live attempt). On every ledger purge tick the relay SHALL set the gauge `ga4_relay_stuck_claims` to the number of stuck claims, and SHALL write one WARN log record per tick with the count when it is above 0, carrying no order id and no buyer id. A stuck claim SHALL NOT be sent again and SHALL NOT be deleted before its normal ledger expiry (90 days). A `claimed` row younger than 5 minutes SHALL NOT be counted.

#### Scenario: A stuck claim raises the gauge and logs a count
- **WHEN** the ledger holds a `claimed` row for `o10` written 6 minutes ago and the purge tick runs
- **THEN** `ga4_relay_stuck_claims` is 1, one WARN record with count 1 is logged, the record contains no order id, and a redelivery of `o10` sends 0 requests
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestPurgeTickCountsStuckClaims`

#### Scenario: A fresh claim is not stuck
- **WHEN** the ledger holds a `claimed` row written 4 minutes 59 seconds ago and the purge tick runs
- **THEN** `ga4_relay_stuck_claims` is 0 and no WARN record is logged
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestPurgeTickIgnoresFreshClaims`

#### Scenario: The gauge falls when a claim is resolved
- **WHEN** a stuck claim exists, then its row expires and the purge removes it, and the purge tick runs again
- **THEN** `ga4_relay_stuck_claims` is 0
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestStuckClaimGaugeFallsAfterPurge`
