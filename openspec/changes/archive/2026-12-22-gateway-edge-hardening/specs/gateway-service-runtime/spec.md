## MODIFIED Requirements

### Requirement: The session revocation consumer always runs and has no consumer group

`app.Run` SHALL start the revocation consumer in every `ENV`. It SHALL read `IDENTITY_EVENTS_TOPIC` through `kafkax.NewConsumerClient` with an empty group, so that every replica reads every partition from the earliest offset and no consumer group exists on the broker. A `SessionRevoked` event SHALL put its session id on the denylist until the event's expiry (24 hours when absent), and the edge SHALL answer `unauthenticated` for a token whose `sid` is on it. While the consumer cannot read the topic it SHALL keep retrying every 5 seconds and `gateway_revocation_consumer_up` SHALL be 0; the consumer state is reported through that gauge and its lag and size gauges. The lag gauge SHALL be recomputed every 5 seconds from the polled end offset of each partition minus the next offset to apply (the start offset for a partition that has applied nothing), so a consumer that stops receiving records reports a growing lag instead of its last value. Kafka is not a readiness check: there SHALL be no producer or broker ping check. The `revocation` check SHALL fail until the consumer has read up to the end offset of every partition that held records when it started, captured as the start and end offsets (a partition whose end offset equals its start offset, whether empty or with every record aged out by retention, and an empty topic are caught up at once, once the offsets are known), and SHALL return nil from then on, even if the broker later becomes unreachable, so a replica never serves while its denylist is behind the revocations that existed at its start, and a later broker outage does not take the pod out of the Service. A record that cannot be decoded SHALL be skipped and logged with its partition and offset only.

#### Scenario: A revoked session is rejected after the event is read
- **WHEN** a `SessionRevoked` event for session "sid-1" is produced to `identity.events` and a token with `sid` "sid-1" is then presented
- **THEN** within 5 s the edge answers `unauthenticated` for that token and still accepts a token with `sid` "sid-2"
- **VERIFIED BY**: team-gateway `internal/revocation` `TestConsumerFeedsDenylistFromTopic`

#### Scenario: Revocations survive a restart
- **WHEN** a revocation was produced, the consumer is stopped, and a new consumer is started on the same topic
- **THEN** the new denylist contains the session id within 5 s
- **VERIFIED BY**: team-gateway `internal/revocation` `TestConsumerReplaysFromEarliestOnRestart`

#### Scenario: The consumer creates no consumer group
- **WHEN** the consumer has read the topic against a real broker
- **THEN** listing the consumer groups of the broker returns none for the gateway
- **VERIFIED BY**: team-gateway `internal/revocation` `TestConsumerCreatesNoConsumerGroup`

#### Scenario: An undecodable record is skipped without logging a key
- **WHEN** a record with a non-protobuf value and key "user-42" is produced
- **THEN** the consumer logs one warn line with the partition and the offset, the line does not contain "user-42", and the next record is still applied
- **VERIFIED BY**: team-gateway `internal/revocation` `TestUndecodableRecordIsSkippedWithoutKey`

#### Scenario: Readiness waits for the denylist to catch up
- **WHEN** 50 `SessionRevoked` events exist on `identity.events` before the gateway starts and the revocation check runs while the consumer has applied fewer than 50, then after it has applied all 50
- **THEN** the check returns an error naming the consumer, then returns nil, and a token whose `sid` is among the 50 is refused as soon as the check is nil
- **VERIFIED BY**: team-gateway `internal/app` `TestRevocationCheckWaitsForCatchUp`

#### Scenario: An empty topic is caught up at once
- **WHEN** the gateway starts against a reachable broker whose `identity.events` topic exists and is empty
- **THEN** the revocation check returns nil within 10 s
- **VERIFIED BY**: team-gateway `internal/revocation` `TestEmptyTopicIsCaughtUpImmediately`

#### Scenario: A broker outage after catch-up does not unset the check
- **WHEN** the consumer has caught up and the broker is then stopped
- **THEN** `gateway_revocation_consumer_up` reads 0 within 15 s while the revocation check keeps returning nil
- **VERIFIED BY**: team-gateway `internal/revocation` `TestCaughtUpStaysAfterBrokerOutage`

#### Scenario: Other event types are ignored
- **WHEN** an `EventEnvelope` of another type or a `SessionRevoked` with an empty session id is applied
- **THEN** the denylist stays empty
- **VERIFIED BY**: team-gateway `internal/revocation` `TestApplyIgnoresOtherEventTypesAndEmptySession`

#### Scenario: An unreachable broker keeps the consumer retrying
- **WHEN** the consumer runs against a closed port for 12 s
- **THEN** `Stats().Up` is false, the denylist is empty, the consumer is still running and no panic occurs
- **VERIFIED BY**: team-gateway `internal/revocation` `TestRunWithUnreachableKafkaFailsOpen`

#### Scenario: Expired entries are dropped
- **WHEN** the expiry of a denylist entry has passed and the prune runs
- **THEN** the entry is no longer held and `Revoked` returns false for it
- **VERIFIED BY**: team-gateway `internal/revocation` `TestExpiredEntriesAreRejectedAndPruned`

#### Scenario: A revoked token is refused on every route
- **WHEN** a token whose `sid` is on the denylist is presented to a public route and to a protected route
- **THEN** both answer `unauthenticated` without an upstream call
- **VERIFIED BY**: team-gateway `internal/edge` `TestRevokedSessionIsRejected`

#### Scenario: A partition whose records all aged out is caught up at once
- **WHEN** the gateway starts against a broker whose `identity.events` partition 0 has start offset 120 and end offset 120 (retention removed every record) and partition 1 has start offset 0 and end offset 3 with 3 records
- **THEN** the revocation check returns an error until the 3 records of partition 1 are applied, then returns nil, and it never waits for a record of partition 0
- **VERIFIED BY**: team-gateway `internal/revocation` `TestCaughtUpIgnoresPartitionWithAllRecordsAgedOut`

#### Scenario: A topic whose every partition aged out is caught up at once
- **WHEN** the gateway starts against a broker whose `identity.events` has end offset 500 and start offset 500 on every partition
- **THEN** the revocation check returns nil within 10 s
- **VERIFIED BY**: team-gateway `internal/revocation` `TestFullyAgedOutTopicIsCaughtUpImmediately`

#### Scenario: A partition with unread records is still waited for
- **WHEN** the gateway starts against a partition with start offset 100 and end offset 105 and the consumer has applied offsets up to 102
- **THEN** the revocation check still returns an error naming the consumer, and returns nil once offset 104 is applied
- **VERIFIED BY**: team-gateway `internal/revocation` `TestCaughtUpWaitsForRecordsAfterStartOffset`

#### Scenario: The lag gauge grows while the consumer is stalled
- **WHEN** the consumer has applied every record (lag 0), the fetch loop then receives nothing while 7 new records are produced, and the next end-offset poll runs
- **THEN** within 10 s `gateway_revocation_consumer_lag` reads 7 and returns to 0 once the 7 records are applied
- **VERIFIED BY**: team-gateway `internal/revocation` `TestLagGaugeGrowsWhenConsumerStalls`

#### Scenario: A partition that never returned a record reports its lag
- **WHEN** a partition has start offset 0 and end offset 4 and the consumer has applied nothing from it
- **THEN** `gateway_revocation_consumer_lag` reads 4
- **VERIFIED BY**: team-gateway `internal/revocation` `TestLagGaugeCountsPartitionWithNoAppliedRecord`

### Requirement: Tokens are verified against the cached JWKS and a bad token never becomes anonymous

The edge SHALL verify bearer tokens with RS256 against the keys of `JWKS_URL`, selected by `kid`, decoded with the SDK `jwtx` wire types, cached for `JWKS_CACHE_TTL` seconds and refreshed once per 10 s on an unknown `kid`. Refreshes SHALL be single-flight: at most one JWKS fetch is in progress at a time, and concurrent requests share its outcome. When the cache is older than `JWKS_CACHE_TTL` and the token's `kid` is cached, the verifier SHALL verify with the cached key at once and refresh in the background, so no request waits for the fetch; only a first fetch or an unknown `kid` waits, for the one shared fetch, bounded by 5 s. A failed fetch SHALL keep the cached keys and SHALL not be retried by requests for 10 s, whatever the number of requests in that time. A token SHALL need `exp` and a non-empty `sub`. A request without a bearer credential SHALL resolve to the anonymous principal with `PUBLIC_SCOPES`; a request with a bearer credential that does not verify SHALL be answered `unauthenticated` with `WWW-Authenticate: Bearer error="invalid_token"`. `app.Run` SHALL start when the JWKS URL is unreachable: it SHALL call `Verifier.Prime` at boot under a 5 s bound, log a failure at warn level without failing boot, and until the first successful fetch SHALL retry `Prime` every 5 s in a background component that stops at the first success or at shutdown. `Verifier.Check` SHALL NOT fetch and SHALL NOT depend on a request arriving.

#### Scenario: A current key verifies
- **WHEN** a token signed by a key published in the JWKS is verified
- **THEN** the claims carry `sub`, `typ`, `scopes` and `sid` from the token
- **VERIFIED BY**: team-gateway `internal/token` `TestVerifierAcceptsCurrentKey`

#### Scenario: A rotated-in key is accepted after one forced refresh
- **WHEN** identity publishes a new `kid` and a token signed by it arrives
- **THEN** the verifier accepts it after one refresh
- **VERIFIED BY**: team-gateway `internal/token` `TestVerifierAcceptsRotatedInKey`

#### Scenario: An unknown key is rejected
- **WHEN** a token signed by a key that is not in the JWKS arrives
- **THEN** the verifier returns an error and the edge answers `unauthenticated`
- **VERIFIED BY**: team-gateway `internal/token` `TestVerifierRejectsUnknownKey`

#### Scenario: A token without expiry or subject is rejected
- **WHEN** a token without `exp`, and then a token without `sub`, is verified
- **THEN** both return an error
- **VERIFIED BY**: team-gateway `internal/token` `TestVerifierRequiresExpAndSub`

#### Scenario: JWKS keys decode through the SDK types
- **WHEN** the JWKS server publishes one RSA key, one key with `kty` "EC" and one RSA key with an empty `kid`
- **THEN** only the RSA key with a `kid` is usable
- **VERIFIED BY**: team-gateway `internal/token` `TestJWKSDocumentDecodesWithSDKTypes`

#### Scenario: An invalid bearer is never downgraded to anonymous
- **WHEN** a request to a public route carries `Authorization: Bearer garbage`
- **THEN** the edge answers `unauthenticated` with the `WWW-Authenticate` header and makes no upstream call
- **VERIFIED BY**: team-gateway `internal/edge` `TestBearerResolution`

#### Scenario: An anonymous caller gets the public scopes only
- **WHEN** a request without credentials calls a procedure gated by the `admin` scope
- **THEN** the edge answers `permission_denied` without an upstream call
- **VERIFIED BY**: team-gateway `internal/edge` `TestRequireProcedureScope`

#### Scenario: The JWKS fetch is retried in the background until it succeeds
- **WHEN** `Run` starts while the JWKS server answers 503 and no request is made, and the server then recovers
- **THEN** within 10 s of the recovery the verifier has fetched the keys, `Check("")` is SERVING, and no further fetch is made by the background component
- **VERIFIED BY**: team-gateway `internal/app` `TestJWKSPrimeRetriesInBackgroundWithoutTraffic`

#### Scenario: Boot does not fail when identity is down
- **WHEN** `Run` starts with `JWKS_URL` pointing at a closed port
- **THEN** the listener accepts connections within 5 s and anonymous public reads are served
- **VERIFIED BY**: team-gateway `internal/app` `TestRunStartsWhenJWKSUnreachable`

#### Scenario: Concurrent requests after the TTL cause one fetch
- **WHEN** the cache is older than `JWKS_CACHE_TTL` and 50 requests with tokens of a cached `kid` are verified concurrently while the JWKS server is healthy
- **THEN** all 50 verify with the cached key without waiting for the fetch and the JWKS server receives exactly 1 request
- **VERIFIED BY**: team-gateway `internal/token` `TestExpiredCacheRefreshIsSingleFlight`

#### Scenario: A slow identity does not stall token verification
- **WHEN** the cache is older than `JWKS_CACHE_TTL`, the JWKS server takes 5 s to answer, and a token of a cached `kid` is verified
- **THEN** `Verify` returns the claims in under 200 ms
- **VERIFIED BY**: team-gateway `internal/token` `TestStaleKeyServedWhileRefreshIsSlow`

#### Scenario: A failed refresh is not retried by every request
- **WHEN** the cache is stale, the JWKS server answers 503, and 100 requests with tokens of a cached `kid` are verified within 10 s
- **THEN** all 100 verify with the stale keys and the JWKS server receives at most 1 request in that 10 s, and a request after the 10 s triggers one more attempt
- **VERIFIED BY**: team-gateway `internal/token` `TestFailedRefreshBacksOff`

#### Scenario: Stale keys keep verifying through an identity outage
- **WHEN** identity is unreachable for longer than `JWKS_CACHE_TTL` after a successful first fetch
- **THEN** tokens of the cached `kid` keep verifying and a token of an unknown `kid` is refused with `unauthenticated` after at most one shared 5 s attempt per 10 s
- **VERIFIED BY**: team-gateway `internal/token` `TestUnknownKidDuringOutageIsRefusedWithOneAttempt`
