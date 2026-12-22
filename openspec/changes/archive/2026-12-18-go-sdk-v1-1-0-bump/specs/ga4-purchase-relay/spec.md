## REMOVED Requirements

### Requirement: Retry and failure handling

**Reason**: The requirement and its scenario "A store outage beyond the delivery attempts is dead-lettered and counted" tie the dead-lettering of a ledger or mapping-store failure to 5 delivery attempts. go-sdk `v1.1.0` retries a failing record by a time budget, so the consumer retries it for 25 s from its first failure.

**Migration**: Replaced by "Delivery retries and store-outage retry budget" in this change. The 5 delivery attempts of `Client.Send` and every other scenario are unchanged.


## ADDED Requirements

### Requirement: Delivery retries and store-outage retry budget
The relay SHALL make at most 5 attempts in total (1 initial + 4 retries) for network errors, HTTP 5xx and 429, with exponential backoff (base 1 s, factor 2, cap 30 s), SHALL NOT retry other 4xx, SHALL NOT write the ledger entry until a 2xx is returned, and WHEN a ledger or mapping-store call keeps failing for the consumer retry budget of 25 s counted from the first failure of a record (`RetryBudget` 25 s, no `MaxAttempts`), THE SYSTEM SHALL dead-letter that record to `GA4_RELAY_DLQ_TOPIC` and count each failed attempt in `ga4_relay_failed_total{reason="store"}`, so a purchase or client-id mapping lost to a warehouse outage is recoverable by replaying the dead-letter topic. Because `Client.Send` blocks up to 40 s on one record (5 attempts of at most 5 s each plus the gaps 1, 2, 4 and 8 s) and the SDK blocks group rebalances while a poll is handled, the relay consumer SHALL set `MaxPollRecords` to 1 so that `MaxPollRecords x 40 s` stays under the 60 s group rebalance timeout, and because a ledger or mapping-store outage costs one record the first call of at most 5 s, the 25 s budget and the last call of at most 5 s, 35 s, it stays under the same timeout. The 5 delivery attempts of `Client.Send` are unchanged.

#### Scenario: Transient failure then success
- **WHEN** the GA4 mock returns 503 twice then 204 for `o1`
- **THEN** exactly 3 requests are made and `Client.Send` returns nil
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestClient_TransientFailureThenSuccess`

#### Scenario: Permanent client error is not retried
- **WHEN** the GA4 mock returns 400 (or any 4xx other than 429, e.g. 403) for `o1`
- **THEN** exactly 1 request is made, `ga4_relay_failed_total{reason="4xx"}` increments by 1, the record goes to the relay DLQ `analytics.ga4-relay.dlq` and the offset is committed without a ledger entry
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestClient_PermanentClientErrorNotRetried`
- **VERIFIED BY**: team-analytics `internal/app` `TestRejectedOrderIsDeadLetteredAndNextOrderSent`

#### Scenario: Rate limited is retried
- **WHEN** the GA4 mock returns 429 once then 204 for `o1`
- **THEN** exactly 2 requests are made, the second after at least 1 s, and the ledger contains `o1`
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestClient_RateLimitedIsRetried`

#### Scenario: Server error backoff schedule
- **WHEN** the GA4 mock returns 500 for every attempt for `o1`
- **THEN** exactly 5 requests are made with gaps of at least 1 s, 2 s, 4 s and 8 s, and none exceeds 30 s
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestClient_ServerErrorBackoffSchedule`

#### Scenario: Retries exhausted
- **WHEN** the GA4 mock returns 503 for all 5 attempts (1 initial + 4 retries) for `o1`
- **THEN** `ga4_relay_failed_total{reason="exhausted"}` increments by 1, the record goes to the relay DLQ topic and consumption continues with the next record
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
- **WHEN** an `OrderPaidEvent` for `o4` is produced to `order.events` on a Redpanda broker while every ledger lookup fails
- **THEN** the record appears on `analytics.ga4-relay.dlq` within 30 s with its original key and the SDK `dlq-*` headers, `ga4_relay_failed_total{reason="store"}` increases by at least 2 within a 500 ms retry budget, the GA4 stub receives 0 requests, and after the ledger recovers replaying that dead-letter record sends exactly 1 request for `o4`
- **VERIFIED BY**: team-analytics `internal/app` `TestStoreOutageIsDeadLetteredWithinTheRetryBudgetAndReplaySends`
