# gateway-service-runtime Specification

## Purpose
Defines how the gateway starts, loads its settings, produces tracking events, follows session revocations and reports health.

## Requirements

### Requirement: Settings take the SDK listener keys and keep the edge keys

`internal/config` SHALL load `Settings` with `config.Load`, composed of the SDK groups `Runtime`, `GRPC`, `Kafka`, `OTel` and `MockData` and the service groups for upstream addresses, edge auth, edge hardening and event topics. `ENV` and `GRPC_PORT` SHALL be required. Settings SHALL declare no dependency enable flag: the only boolean switches SHALL be `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED`. Every edge key that is not an SDK group key (`RATE_LIMIT_RPS`, `RATE_LIMIT_BURST`, `CALL_TIMEOUT_SECONDS`, `RETRY_MAX`, `AI_CALL_TIMEOUT_SECONDS`, `TRACK_RATE_LIMIT_RPS`, `TRACK_RATE_LIMIT_BURST`, `STREAM_MAX_REQUEST_BYTES`, `STREAM_REVOCATION_CHECK_SECONDS`, `DIAL_TIMEOUT_SECONDS`, `JWKS_URL`, `JWKS_CACHE_TTL`, `PUBLIC_SCOPES`, `CORS_ORIGINS`, `TRUSTED_PROXIES`, `PROMETHEUS_URL`, `JAEGER_QUERY_URL`, `JAEGER_UI_URL`, `KAFKA_ANALYTICS_TOPIC`, `IDENTITY_EVENTS_TOPIC` and the sixteen `UPSTREAM_*_ADDR`) SHALL keep its name, unit and default. The one new key SHALL be `TRACK_PUBLISH_TIMEOUT` (default `2s`). Every `UPSTREAM_*_ADDR` SHALL be required in every `ENV`: an empty value is refused and no upstream has a disabled or fallback mode. `config.Load` SHALL refuse, naming the key, a `JWKS_URL` that is empty, a `JWKS_CACHE_TTL` of 0 or less, a `RETRY_MAX` below 0, a `TRACK_PUBLISH_TIMEOUT` of 0 or less and an empty upstream address. `.env.example` SHALL list exactly the declared keys.

#### Scenario: Settings declare no dependency enable flags
- **WHEN** the declared env keys of Settings are listed
- **THEN** no key other than `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED` ends in `_ENABLED`, and `KAFKA_ENABLED`, `EDGE_REFLECTION_ENABLED`, `HTTP_PORT` and `SHUTDOWN_GRACE_SECONDS` are not declared
- **VERIFIED BY**: `gateway` `internal/config` `TestNoDependencyEnableFlags`

#### Scenario: ENV is required
- **WHEN** config loads with `ENV` unset
- **THEN** `Load` returns an error naming `ENV`
- **VERIFIED BY**: `gateway` `internal/config` `TestLoadRequiresEnv`

#### Scenario: The listen port is required
- **WHEN** config loads with `ENV=local`, `JWKS_URL` set and `GRPC_PORT` unset
- **THEN** `Load` returns an error naming `GRPC_PORT`
- **VERIFIED BY**: `gateway` `internal/config` `TestLoadRequiresListenPort`

#### Scenario: Defaults and overrides
- **WHEN** config loads with only `ENV=local`, `GRPC_PORT=9090` and `JWKS_URL` set, then again with `RATE_LIMIT_RPS=1000` and `SHUTDOWN_GRACE=3s`
- **THEN** the first has `RATE_LIMIT_RPS` 20, `RATE_LIMIT_BURST` 40, `CALL_TIMEOUT_SECONDS` 5, `RETRY_MAX` 2, `JWKS_CACHE_TTL` 300, `TRACK_PUBLISH_TIMEOUT` 2s, `SHUTDOWN_GRACE` 10s, `KAFKA_BROKERS` localhost:9092 and reflection off, and the second has rate 1000 and grace 3s
- **VERIFIED BY**: `gateway` `internal/config` `TestLoadDefaultsAndOverrides`

#### Scenario: A missing JWKS URL is rejected in every environment
- **WHEN** config loads with `ENV=local`, `GRPC_PORT=8080` and `JWKS_URL` empty
- **THEN** `Load` returns an error naming `JWKS_URL`
- **VERIFIED BY**: `gateway` `internal/config` `TestLoadRequiresJWKSURL`

#### Scenario: An empty upstream address is rejected
- **WHEN** config loads with `UPSTREAM_ORDER_ADDR` set to the empty string
- **THEN** `Load` returns an error naming `UPSTREAM_ORDER_ADDR` and does not substitute the default
- **VERIFIED BY**: `gateway` `internal/config` `TestLoadRefusesEmptyUpstreamAddr`

#### Scenario: An out-of-range bound is rejected
- **WHEN** config loads once each with `JWKS_CACHE_TTL=0`, `RETRY_MAX=-1`, `TRACK_PUBLISH_TIMEOUT=0s` and `TRACK_PUBLISH_TIMEOUT=-1s`
- **THEN** each `Load` returns an error naming the offending key
- **VERIFIED BY**: `gateway` `internal/config` `TestLoadRefusesInvalidBounds`

#### Scenario: Retired keys are ignored
- **WHEN** config loads with `HTTP_PORT=7000`, `KAFKA_ENABLED=false`, `SHUTDOWN_GRACE_SECONDS=99` and `GRPC_PORT=8080` set
- **THEN** the port is 8080, the shutdown grace is 10s and no field takes the retired values
- **VERIFIED BY**: `gateway` `internal/config` `TestRetiredKeysAreIgnored`

#### Scenario: An explicit empty URL disables a cockpit source
- **WHEN** config loads with `PROMETHEUS_URL` and `JAEGER_QUERY_URL` set to the empty string
- **THEN** both settings are empty and the cockpit handler returns zeroed values and no traces
- **VERIFIED BY**: `gateway` `internal/config` `TestEmptyCockpitURLsStayEmpty`

#### Scenario: Env example matches the settings
- **WHEN** `.env.example` is compared with the Settings keys
- **THEN** every declared key is listed and no other key appears
- **VERIFIED BY**: `gateway` `internal/config` `TestEnvExampleInSync`

### Requirement: The analytics producer is always the Kafka producer

`app.Run` SHALL build the analytics producer with `kafkax.NewProducer` from `KAFKA_BROKERS` in every `ENV`; there SHALL be no no-op producer. `POST /api/track` SHALL wrap each accepted event in an `EventEnvelope`, produce it to `KAFKA_ANALYTICS_TOPIC` keyed by the session id (else the anonymous id, else the listing id), and the record SHALL carry the `traceparent` and `x-request-id` headers. A produce failure SHALL be logged at warn level and SHALL NOT change the 202 answer. Each publish SHALL be bounded by `TRACK_PUBLISH_TIMEOUT`.

#### Scenario: A beacon becomes a keyed record with trace headers
- **WHEN** a valid view beacon with session id "s-1" and `X-Request-Id` "req-1" is posted to `/api/track` against a real broker
- **THEN** one record appears on `analytics.events` with key "s-1", an `EventEnvelope` of type `platform.analytics.v1.TrackingEvent`, and the headers `traceparent` and `x-request-id` equal to "req-1"
- **VERIFIED BY**: `gateway` `internal/events` `TestKafkaPublisherProducesKeyedRecordWithHeaders`

#### Scenario: A produce failure still answers 202
- **WHEN** the publisher returns an error for a valid beacon
- **THEN** `/api/track` answers 202, one warn line `publish tracking event` is logged and nothing else changes
- **VERIFIED BY**: `gateway` `internal/edge` `TestTrackAcceptsBeaconWhenPublishFails`

#### Scenario: A stuck broker cannot hold the beacon
- **WHEN** the publisher blocks until its context ends and `TRACK_PUBLISH_TIMEOUT` is 200ms
- **THEN** `/api/track` answers 202 within 1 s and the publisher's context error is logged
- **VERIFIED BY**: `gateway` `internal/edge` `TestTrackPublishIsBoundedByTimeout`

#### Scenario: A malformed beacon is rejected without a publish
- **WHEN** a beacon with no recognizable event type is posted
- **THEN** `/api/track` answers 400 and the publisher is not called
- **VERIFIED BY**: `gateway` `internal/edge` `TestHandleTrackUnknownTypeStillRejected`

#### Scenario: The producer has no disabled mode
- **WHEN** `Run` starts with the broker address of a closed port and `KAFKA_ENABLED=false` in the environment
- **THEN** `Run` still builds the producer (the variable is not read) and serves, `Check("liveness")` is SERVING, and `Check("")` stays NOT_SERVING because the revocation consumer has not caught up
- **VERIFIED BY**: `gateway` `internal/app` `TestProducerIsBuiltWithoutEnableFlag`

### Requirement: The session revocation consumer always runs and has no consumer group

`app.Run` SHALL start the revocation consumer in every `ENV`. It SHALL read `IDENTITY_EVENTS_TOPIC` through `kafkax.NewConsumerClient` with an empty group, so that every replica reads every partition from the earliest offset and no consumer group exists on the broker. A `SessionRevoked` event SHALL put its session id on the denylist until the event's expiry (24 hours when absent), and the edge SHALL answer `unauthenticated` for a token whose `sid` is on it. While the consumer cannot read the topic it SHALL keep retrying every 5 seconds and `gateway_revocation_consumer_up` SHALL be 0; the consumer state is reported through that gauge and its lag and size gauges. The lag gauge SHALL be recomputed every 5 seconds from the polled end offset of each partition minus the next offset to apply (the start offset for a partition that has applied nothing), so a consumer that stops receiving records reports a growing lag instead of its last value. Kafka is not a readiness check: there SHALL be no producer or broker ping check. The `revocation` check SHALL fail until the consumer has read up to the end offset of every partition that held records when it started, captured as the start and end offsets (a partition whose end offset equals its start offset, whether empty or with every record aged out by retention, and an empty topic are caught up at once, once the offsets are known), and SHALL return nil from then on, even if the broker later becomes unreachable, so a replica never serves while its denylist is behind the revocations that existed at its start, and a later broker outage does not take the pod out of the Service. A record that cannot be decoded SHALL be skipped and logged with its partition and offset only.

#### Scenario: A revoked session is rejected after the event is read
- **WHEN** a `SessionRevoked` event for session "sid-1" is produced to `identity.events` and a token with `sid` "sid-1" is then presented
- **THEN** within 5 s the edge answers `unauthenticated` for that token and still accepts a token with `sid` "sid-2"
- **VERIFIED BY**: `gateway` `internal/revocation` `TestConsumerFeedsDenylistFromTopic`

#### Scenario: Revocations survive a restart
- **WHEN** a revocation was produced, the consumer is stopped, and a new consumer is started on the same topic
- **THEN** the new denylist contains the session id within 5 s
- **VERIFIED BY**: `gateway` `internal/revocation` `TestConsumerReplaysFromEarliestOnRestart`

#### Scenario: The consumer creates no consumer group
- **WHEN** the consumer has read the topic against a real broker
- **THEN** listing the consumer groups of the broker returns none for the gateway
- **VERIFIED BY**: `gateway` `internal/revocation` `TestConsumerCreatesNoConsumerGroup`

#### Scenario: An undecodable record is skipped without logging a key
- **WHEN** a record with a non-protobuf value and key "user-42" is produced
- **THEN** the consumer logs one warn line with the partition and the offset, the line does not contain "user-42", and the next record is still applied
- **VERIFIED BY**: `gateway` `internal/revocation` `TestUndecodableRecordIsSkippedWithoutKey`

#### Scenario: Readiness waits for the denylist to catch up
- **WHEN** 50 `SessionRevoked` events exist on `identity.events` before the gateway starts and the revocation check runs while the consumer has applied fewer than 50, then after it has applied all 50
- **THEN** the check returns an error naming the consumer, then returns nil, and a token whose `sid` is among the 50 is refused as soon as the check is nil
- **VERIFIED BY**: `gateway` `internal/app` `TestRevocationCheckWaitsForCatchUp`

#### Scenario: An empty topic is caught up at once
- **WHEN** the gateway starts against a reachable broker whose `identity.events` topic exists and is empty
- **THEN** the revocation check returns nil within 10 s
- **VERIFIED BY**: `gateway` `internal/revocation` `TestEmptyTopicIsCaughtUpImmediately`

#### Scenario: A broker outage after catch-up does not unset the check
- **WHEN** the consumer has caught up and the broker is then stopped
- **THEN** `gateway_revocation_consumer_up` reads 0 within 15 s while the revocation check keeps returning nil
- **VERIFIED BY**: `gateway` `internal/revocation` `TestCaughtUpStaysAfterBrokerOutage`

#### Scenario: Other event types are ignored
- **WHEN** an `EventEnvelope` of another type or a `SessionRevoked` with an empty session id is applied
- **THEN** the denylist stays empty
- **VERIFIED BY**: `gateway` `internal/revocation` `TestApplyIgnoresOtherEventTypesAndEmptySession`

#### Scenario: An unreachable broker keeps the consumer retrying
- **WHEN** the consumer runs against a closed port for 12 s
- **THEN** `Stats().Up` is false, the denylist is empty, the consumer is still running and no panic occurs
- **VERIFIED BY**: `gateway` `internal/revocation` `TestRunWithUnreachableKafkaFailsOpen`

#### Scenario: Expired entries are dropped
- **WHEN** the expiry of a denylist entry has passed and the prune runs
- **THEN** the entry is no longer held and `Revoked` returns false for it
- **VERIFIED BY**: `gateway` `internal/revocation` `TestExpiredEntriesAreRejectedAndPruned`

#### Scenario: A revoked token is refused on every route
- **WHEN** a token whose `sid` is on the denylist is presented to a public route and to a protected route
- **THEN** both answer `unauthenticated` without an upstream call
- **VERIFIED BY**: `gateway` `internal/edge` `TestRevokedSessionIsRejected`

#### Scenario: A partition whose records all aged out is caught up at once
- **WHEN** the gateway starts against a broker whose `identity.events` partition 0 has start offset 120 and end offset 120 (retention removed every record) and partition 1 has start offset 0 and end offset 3 with 3 records
- **THEN** the revocation check returns an error until the 3 records of partition 1 are applied, then returns nil, and it never waits for a record of partition 0
- **VERIFIED BY**: `gateway` `internal/revocation` `TestCaughtUpIgnoresPartitionWithAllRecordsAgedOut`

#### Scenario: A topic whose every partition aged out is caught up at once
- **WHEN** the gateway starts against a broker whose `identity.events` has end offset 500 and start offset 500 on every partition
- **THEN** the revocation check returns nil within 10 s
- **VERIFIED BY**: `gateway` `internal/revocation` `TestFullyAgedOutTopicIsCaughtUpImmediately`

#### Scenario: A partition with unread records is still waited for
- **WHEN** the gateway starts against a partition with start offset 100 and end offset 105 and the consumer has applied offsets up to 102
- **THEN** the revocation check still returns an error naming the consumer, and returns nil once offset 104 is applied
- **VERIFIED BY**: `gateway` `internal/revocation` `TestCaughtUpWaitsForRecordsAfterStartOffset`

#### Scenario: The lag gauge grows while the consumer is stalled
- **WHEN** the consumer has applied every record (lag 0), the fetch loop then receives nothing while 7 new records are produced, and the next end-offset poll runs
- **THEN** within 10 s `gateway_revocation_consumer_lag` reads 7 and returns to 0 once the 7 records are applied
- **VERIFIED BY**: `gateway` `internal/revocation` `TestLagGaugeGrowsWhenConsumerStalls`

#### Scenario: A partition that never returned a record reports its lag
- **WHEN** a partition has start offset 0 and end offset 4 and the consumer has applied nothing from it
- **THEN** `gateway_revocation_consumer_lag` reads 4
- **VERIFIED BY**: `gateway` `internal/revocation` `TestLagGaugeCountsPartitionWithNoAppliedRecord`

### Requirement: Health reports readiness as the overall status and liveness independently

The gateway SHALL serve `grpc.health.v1.Health/Check` through its Connect mux, backed by `healthx`. The service `""` (readiness) SHALL be SERVING only once the revocation consumer has caught up (see the revocation requirement) and the JWKS has been fetched at least once; the gateway SHALL register no Kafka check and no Postgres check (it holds no database), so a broker outage after start does not change readiness. The service `liveness` SHALL be SERVING from start, SHALL stay SERVING while any dependency is down (before and after catch-up), and both SHALL become NOT_SERVING when shutdown starts. A check of an unknown service name SHALL answer `not_found`. `GET /healthz` SHALL answer 200 `ok` without consulting any dependency. The health handler SHALL be mounted outside the bearer resolution, the per-IP rate limit, the procedure policy tables and the request-id interceptor, and SHALL carry no data beyond SERVING or NOT_SERVING.

#### Scenario: Readiness is SERVING when the denylist has caught up and the JWKS is available
- **WHEN** the gateway runs against a reachable broker and a JWKS server and `Check("")` is called over the gRPC protocol on its listener
- **THEN** within 10 s the status is SERVING
- **VERIFIED BY**: `gateway` `internal/app` `TestHealthServingWhenDependenciesUp`

#### Scenario: Readiness waits for the first JWKS fetch
- **WHEN** the gateway starts while the JWKS server answers 503
- **THEN** `Check("")` is NOT_SERVING and `Check("liveness")` is SERVING, and after the JWKS server recovers `Check("")` is SERVING within 10 s
- **VERIFIED BY**: `gateway` `internal/app` `TestReadinessWaitsForJWKS`

#### Scenario: A broker outage after start does not change readiness
- **WHEN** the gateway is ready and the broker is then stopped
- **THEN** for 12 s `Check("")` stays SERVING, `Check("liveness")` stays SERVING and `GET /healthz` answers 200
- **VERIFIED BY**: `gateway` `internal/app` `TestReadinessIgnoresKafkaAfterCatchUp`

#### Scenario: A gateway that starts without a broker is not ready
- **WHEN** the gateway starts with the broker stopped
- **THEN** `Check("")` is NOT_SERVING, `Check("liveness")` is SERVING and `GET /healthz` answers 200, and after the broker starts `Check("")` is SERVING within 15 s
- **VERIFIED BY**: `gateway` `internal/app` `TestStartWithoutBrokerIsNotReadyUntilCaughtUp`

#### Scenario: An identity outage after the first fetch does not flip readiness
- **WHEN** the JWKS server is stopped after the first successful fetch
- **THEN** `Check("")` stays SERVING for 12 s and a token signed by a cached key still verifies
- **VERIFIED BY**: `gateway` `internal/app` `TestReadyAfterJWKSOutageWithCachedKeys`

#### Scenario: A health check needs no bearer token and is not rate limited
- **WHEN** `Check("")` is called 200 times in 1 s without an `Authorization` header while `RATE_LIMIT_RPS` is 1 and `RATE_LIMIT_BURST` is 1
- **THEN** every call returns SERVING or NOT_SERVING (never `unauthenticated`, `permission_denied` or `resource_exhausted`) and the response carries no `X-Request-Id` header
- **VERIFIED BY**: `gateway` `internal/app` `TestHealthCheckBypassesAuthAndRateLimit`

#### Scenario: An unknown health service is not found
- **WHEN** `Check("billing")` is called
- **THEN** the call fails with `not_found`
- **VERIFIED BY**: `gateway` `internal/app` `TestHealthUnknownServiceIsNotFound`

#### Scenario: The health check speaks the gRPC protocol on the edge port
- **WHEN** a plain `grpc.NewClient` with insecure credentials calls `Check("liveness")` on the gateway listener
- **THEN** the call succeeds with SERVING
- **VERIFIED BY**: `gateway` `internal/app` `TestHealthCheckOverGRPCProtocol`

#### Scenario: The process health route is unchanged
- **WHEN** `GET /healthz` is called while the broker and the JWKS are unavailable
- **THEN** the answer is 200 with body `ok`
- **VERIFIED BY**: `gateway` `internal/app` `TestHealthzIsProcessLiveness`

### Requirement: Tokens are verified against the cached JWKS and a bad token never becomes anonymous

The edge SHALL verify bearer tokens with RS256 against the keys of `JWKS_URL`, selected by `kid`, decoded with the SDK `jwtx` wire types, cached for `JWKS_CACHE_TTL` seconds and refreshed once per 10 s on an unknown `kid`. Refreshes SHALL be single-flight: at most one JWKS fetch is in progress at a time, and concurrent requests share its outcome. When the cache is older than `JWKS_CACHE_TTL` and the token's `kid` is cached, the verifier SHALL verify with the cached key at once and refresh in the background, so no request waits for the fetch; only a first fetch or an unknown `kid` waits, for the one shared fetch, bounded by 5 s. A failed fetch SHALL keep the cached keys and SHALL not be retried by requests for 10 s, whatever the number of requests in that time. A token SHALL need `exp` and a non-empty `sub`. A request without a bearer credential SHALL resolve to the anonymous principal with `PUBLIC_SCOPES`; a request with a bearer credential that does not verify SHALL be answered `unauthenticated` with `WWW-Authenticate: Bearer error="invalid_token"`. `app.Run` SHALL start when the JWKS URL is unreachable: it SHALL call `Verifier.Prime` at boot under a 5 s bound, log a failure at warn level without failing boot, and until the first successful fetch SHALL retry `Prime` every 5 s in a background component that stops at the first success or at shutdown. `Verifier.Check` SHALL NOT fetch and SHALL NOT depend on a request arriving.

#### Scenario: A current key verifies
- **WHEN** a token signed by a key published in the JWKS is verified
- **THEN** the claims carry `sub`, `typ`, `scopes` and `sid` from the token
- **VERIFIED BY**: `gateway` `internal/token` `TestVerifierAcceptsCurrentKey`

#### Scenario: A rotated-in key is accepted after one forced refresh
- **WHEN** identity publishes a new `kid` and a token signed by it arrives
- **THEN** the verifier accepts it after one refresh
- **VERIFIED BY**: `gateway` `internal/token` `TestVerifierAcceptsRotatedInKey`

#### Scenario: An unknown key is rejected
- **WHEN** a token signed by a key that is not in the JWKS arrives
- **THEN** the verifier returns an error and the edge answers `unauthenticated`
- **VERIFIED BY**: `gateway` `internal/token` `TestVerifierRejectsUnknownKey`

#### Scenario: A token without expiry or subject is rejected
- **WHEN** a token without `exp`, and then a token without `sub`, is verified
- **THEN** both return an error
- **VERIFIED BY**: `gateway` `internal/token` `TestVerifierRequiresExpAndSub`

#### Scenario: JWKS keys decode through the SDK types
- **WHEN** the JWKS server publishes one RSA key, one key with `kty` "EC" and one RSA key with an empty `kid`
- **THEN** only the RSA key with a `kid` is usable
- **VERIFIED BY**: `gateway` `internal/token` `TestJWKSDocumentDecodesWithSDKTypes`

#### Scenario: An invalid bearer is never downgraded to anonymous
- **WHEN** a request to a public route carries `Authorization: Bearer garbage`
- **THEN** the edge answers `unauthenticated` with the `WWW-Authenticate` header and makes no upstream call
- **VERIFIED BY**: `gateway` `internal/edge` `TestBearerResolution`

#### Scenario: An anonymous caller gets the public scopes only
- **WHEN** a request without credentials calls a procedure gated by a staff permission
- **THEN** the edge answers `permission_denied` without an upstream call
- **VERIFIED BY**: `gateway` `internal/edge` `TestRequireProcedureScope`

#### Scenario: The JWKS fetch is retried in the background until it succeeds
- **WHEN** `Run` starts while the JWKS server answers 503 and no request is made, and the server then recovers
- **THEN** within 10 s of the recovery the verifier has fetched the keys, `Check("")` is SERVING, and no further fetch is made by the background component
- **VERIFIED BY**: `gateway` `internal/app` `TestJWKSPrimeRetriesInBackgroundWithoutTraffic`

#### Scenario: Boot does not fail when identity is down
- **WHEN** `Run` starts with `JWKS_URL` pointing at a closed port
- **THEN** the listener accepts connections within 5 s and anonymous public reads are served
- **VERIFIED BY**: `gateway` `internal/app` `TestRunStartsWhenJWKSUnreachable`

#### Scenario: Concurrent requests after the TTL cause one fetch
- **WHEN** the cache is older than `JWKS_CACHE_TTL` and 50 requests with tokens of a cached `kid` are verified concurrently while the JWKS server is healthy
- **THEN** all 50 verify with the cached key without waiting for the fetch and the JWKS server receives exactly 1 request
- **VERIFIED BY**: `gateway` `internal/token` `TestExpiredCacheRefreshIsSingleFlight`

#### Scenario: A slow identity does not stall token verification
- **WHEN** the cache is older than `JWKS_CACHE_TTL`, the JWKS server takes 5 s to answer, and a token of a cached `kid` is verified
- **THEN** `Verify` returns the claims in under 200 ms
- **VERIFIED BY**: `gateway` `internal/token` `TestStaleKeyServedWhileRefreshIsSlow`

#### Scenario: A failed refresh is not retried by every request
- **WHEN** the cache is stale, the JWKS server answers 503, and 100 requests with tokens of a cached `kid` are verified within 10 s
- **THEN** all 100 verify with the stale keys and the JWKS server receives at most 1 request in that 10 s, and a request after the 10 s triggers one more attempt
- **VERIFIED BY**: `gateway` `internal/token` `TestFailedRefreshBacksOff`

#### Scenario: Stale keys keep verifying through an identity outage
- **WHEN** identity is unreachable for longer than `JWKS_CACHE_TTL` after a successful first fetch
- **THEN** tokens of the cached `kid` keep verifying and a token of an unknown `kid` is refused with `unauthenticated` after at most one shared 5 s attempt per 10 s
- **VERIFIED BY**: `gateway` `internal/token` `TestUnknownKidDuringOutageIsRefusedWithOneAttempt`

### Requirement: Upstream reads retry on Unavailable, writes and AI calls do not

`callRead` SHALL run each read under `resilience.Retry` with `RETRY_MAX + 1` attempts, a 50 ms base and 200 ms maximum backoff, retrying only `Unavailable`. There SHALL be no circuit breaker: the SDK retry is the only resilience policy on the read path and no `UPSTREAM_BREAKER_*` key exists. An error caused by the caller's context (the request was cancelled, or its deadline, for example from `Connect-Timeout-Ms`, expired before the attempt's own timeout) SHALL NOT be retried, and `callRead` SHALL stop retrying as soon as the caller's context is done. A `DeadlineExceeded` from the attempt's own `CALL_TIMEOUT_SECONDS` and any business error (`NotFound`, `PermissionDenied`, `InvalidArgument`, `FailedPrecondition`, `ResourceExhausted`) SHALL NOT be retried. `callWrite` and `callAI` SHALL make exactly one attempt. Each upstream attempt SHALL be counted in the `attempts` field of the `edge.request` line.

#### Scenario: A read retries Unavailable up to RETRY_MAX
- **WHEN** an upstream read returns `Unavailable` twice and then succeeds with `RETRY_MAX` 2
- **THEN** the call succeeds and the `edge.request` line reports `attempts` 3
- **VERIFIED BY**: `gateway` `internal/edge` `TestCallReadRetriesUnavailableUpToRetryMax`

#### Scenario: A persistent outage stops after RETRY_MAX plus one attempts
- **WHEN** an upstream read returns `Unavailable` on every attempt with `RETRY_MAX` 2
- **THEN** the call fails with `unavailable` after exactly 3 upstream calls
- **VERIFIED BY**: `gateway` `internal/edge` `TestCallReadStopsAfterRetryMaxPlusOne`

#### Scenario: A business error is not retried
- **WHEN** an upstream read returns `NotFound`, then `DeadlineExceeded`, then `ResourceExhausted` in three separate calls
- **THEN** each call makes exactly one upstream attempt
- **VERIFIED BY**: `gateway` `internal/edge` `TestCallReadRetriesOnlyUnavailable`

#### Scenario: A caller deadline or cancellation is not retried
- **WHEN** a read is made with a caller context cancelled mid-call, and another with a caller deadline of 1 ms against an upstream that blocks
- **THEN** each makes exactly one upstream attempt and returns within 1 s of the cancellation or deadline
- **VERIFIED BY**: `gateway` `internal/edge` `TestCallerDeadlineAndCancelAreNotRetried`

#### Scenario: A failing upstream is called on every read
- **WHEN** 20 consecutive reads against one service each get `Unavailable` on every attempt with `RETRY_MAX` 0
- **THEN** each of the 20 reaches the upstream once (20 upstream calls in total), so no breaker short-circuits a read
- **VERIFIED BY**: `gateway` `internal/edge` `TestNoBreakerEveryReadReachesUpstream`

#### Scenario: A write and an AI call make one attempt
- **WHEN** an order write and a `MagicListing` call each get `Unavailable` from the upstream
- **THEN** each makes exactly one upstream call and reports `attempts` 1
- **VERIFIED BY**: `gateway` `internal/edge` `TestWriteAndAICallsAreSingleAttempt`

### Requirement: The edge forwards principal, request id and idempotency key unchanged

For every upstream call the edge SHALL set `x-principal-id`, `x-principal-type`, `x-principal-scopes` and `x-request-id` from the resolved principal and the validated request id, set `x-client-ip` and `x-client-user-agent` from edge-observed values, and overwrite any inbound value of those keys. The anonymous principal SHALL be forwarded with id `anonymous`, type `anonymous` and the public scopes. A client `Idempotency-Key` SHALL be forwarded as `idempotency-key` only when, after surrounding whitespace is trimmed, it is 1 to 255 printable ASCII characters and the header appears once; the check applies to the procedures that forward a key (today `CreateOrder`); otherwise (including a repeated header) the call SHALL be refused with `invalid_argument` and the message `invalid Idempotency-Key header: must be a single printable-ASCII value of at most 255 characters`. A client `X-Request-Id` SHALL be kept only when it matches `^[A-Za-z0-9._-]{1,64}$`.

#### Scenario: Spoofed principal headers are overwritten
- **WHEN** a client sends `x-principal-id: admin-1` and `x-principal-scopes: admin` with a valid user token
- **THEN** the upstream receives the token's subject and scopes and never the client's values
- **VERIFIED BY**: `gateway` `internal/edge` `TestRefreshSessionForwardedPublicDropsSpoofedPrincipalHeaders`

#### Scenario: The anonymous principal is forwarded with the public scopes
- **WHEN** a request without credentials reaches the search upstream
- **THEN** the upstream metadata holds `x-principal-id` "anonymous", `x-principal-type` "anonymous" and the `PUBLIC_SCOPES` list
- **VERIFIED BY**: `gateway` `internal/edge` `TestAnonymousPrincipalIsForwardedWithPublicScopes`

#### Scenario: A valid idempotency key is forwarded
- **WHEN** a client sends `Idempotency-Key: ord-123`
- **THEN** the upstream metadata holds `idempotency-key` "ord-123"
- **VERIFIED BY**: `gateway` `internal/edge` `TestIdempotencyKeyForwardedAndValidated`

#### Scenario: An invalid idempotency key is refused
- **WHEN** a client sends a key of 256 characters, then a key with a control character, then an empty key
- **THEN** each call is refused with `invalid_argument` and the fixed message and no upstream call is made
- **VERIFIED BY**: `gateway` `internal/edge` `TestValidIdempotencyKey`

#### Scenario: A repeated idempotency key is refused
- **WHEN** a client sends two `Idempotency-Key` headers to `CreateOrder`, and separately sends one key padded with spaces (`  ord-123  `)
- **THEN** the repeated header is refused with `invalid_argument`, the fixed message and no upstream call, and the padded key is forwarded as `ord-123`
- **VERIFIED BY**: `gateway` `internal/edge` `TestRepeatedIdempotencyKeyIsRefusedAndWhitespaceTrimmed`

#### Scenario: An unsafe request id is replaced
- **WHEN** a client sends `X-Request-Id` of 65 characters, then one containing a space
- **THEN** a fresh id is forwarded and echoed in `X-Request-Id`
- **VERIFIED BY**: `gateway` `internal/edge` `TestRequestIDIsValidatedBeforeForwarding`

#### Scenario: Client context cannot be spoofed
- **WHEN** a client sends `X-Forwarded-For` from a peer that is not in `TRUSTED_PROXIES`
- **THEN** `x-client-ip` is the socket peer address
- **VERIFIED BY**: `gateway` `internal/edge` `TestClientContextDirectIgnoresSpoofedHeaders`

### Requirement: Shutdown drains health first and stops within the grace period

On SIGINT or SIGTERM the gateway SHALL turn the health services NOT_SERVING, wait `SHUTDOWN_DRAIN_DELAY`, stop accepting connections, let in-flight requests finish for at most `SHUTDOWN_GRACE` and close the Kafka producer, the revocation consumer, the upstream connections and the telemetry providers. `Run` SHALL return within `SHUTDOWN_DRAIN_DELAY + SHUTDOWN_GRACE` plus 1 s. A listener that cannot bind SHALL end `Run` with that error.

#### Scenario: Health drains before the server stops
- **WHEN** the context of `Run` is cancelled with `SHUTDOWN_DRAIN_DELAY` of 300ms
- **THEN** `Check("")` and `Check("liveness")` answer NOT_SERVING during the delay while the listener still accepts connections
- **VERIFIED BY**: `gateway` `internal/app` `TestHealthDrainsBeforeServerStops`

#### Scenario: Run returns within the grace period
- **WHEN** the context is cancelled while a request that never finishes is in flight and `SHUTDOWN_GRACE` is 1s
- **THEN** `Run` returns within 3 s and the listener is closed
- **VERIFIED BY**: `gateway` `internal/app` `TestRunShutsDownWithinGrace`

#### Scenario: A busy port fails boot
- **WHEN** `Run` starts with `GRPC_PORT` of a port that is already bound
- **THEN** `Run` returns a non-nil error within 5 s
- **VERIFIED BY**: `gateway` `internal/app` `TestRunFailsWhenPortIsBusy`

### Requirement: Logs and telemetry use the SDK and keep the edge.request fields

The gateway SHALL build its logger with `logx` and its tracer and meter with `otelx`. `OTEL_ENABLED=false` SHALL install no exporter. The `edge.request` line SHALL carry the fields `method`, `principal_kind`, `code`, `latency_ms`, `request_id` and `attempts`, SHALL carry `principal_fp` for a user or service principal, and SHALL gain `trace_id` from the context. It SHALL NOT carry the raw principal id under any key, including `principal` and `principal_id`. No log line SHALL contain a bearer token, a request body or a Kafka record key. The revocation gauges `gateway_revocation_consumer_up`, `gateway_revocation_consumer_lag` and `gateway_revocation_denylist_size` SHALL be registered on the global meter.

#### Scenario: The edge.request line keeps its fields
- **WHEN** one unary call is served with `X-Request-Id` "req-9"
- **THEN** the log line `edge.request` has `method`, `principal_kind`, `code`, `latency_ms`, `request_id` "req-9" and `attempts`, with `request_id` appearing once
- **VERIFIED BY**: `gateway` `internal/edge` `TestEdgeRequestLineKeepsFields`

#### Scenario: A token never reaches the logs
- **WHEN** a call with an invalid `Authorization: Bearer <token>` is served and refused as `unauthenticated`
- **THEN** no captured log line contains the token string
- **VERIFIED BY**: `gateway` `internal/edge` `TestBearerTokenIsNeverLogged`

#### Scenario: Telemetry is disabled by default
- **WHEN** `Run` starts with `OTEL_ENABLED` unset
- **THEN** no OTLP connection is attempted and startup is unaffected
- **VERIFIED BY**: `gateway` `internal/app` `TestOTelDisabledByDefault`

#### Scenario: The revocation gauges report the consumer state
- **WHEN** the consumer is down, then up with two denylist entries
- **THEN** the gauges read up 0 and size 0, then up 1 and size 2
- **VERIFIED BY**: `gateway` `internal/revocation` `TestRevocationGaugesReportConsumerState`

### Requirement: Strict environments refuse missing or unsafe configuration and an unrecognised ENV fails at load

WHEN `ENV` is staging, stage, prod or production, `config.Load` SHALL refuse a missing `KAFKA_BROKERS` and a non-empty `MOCK_DATA`, and SHALL name the offending key. `MOCK_DATA` SHALL be refused before any other validation error is reported. In every `ENV`, a `MOCK_DATA` adapter name the gateway does not declare SHALL fail `app.Run` before a port is opened. The refusal of `GRPC_REFLECTION_ENABLED=true` applies to every `ENV` other than `local` and `test`. An `ENV` outside `local`, `test`, `staging`, `stage`, `prod` and `production` (the four strict names matched case-insensitively), for example `dev`, SHALL fail `Load` with an error that names `ENV`, whatever the other settings are.

#### Scenario: Kafka brokers are required in a strict environment
- **WHEN** config loads with `ENV=prod` and `KAFKA_BROKERS` unset
- **THEN** `Load` returns an error naming `KAFKA_BROKERS`
- **VERIFIED BY**: `gateway` `internal/config` `TestStrictEnvRequiresKafkaBrokers`

#### Scenario: Mock data is refused in a strict environment before other errors
- **WHEN** config loads with `ENV=staging`, `MOCK_DATA=cockpit` and `GRPC_PORT` unset
- **THEN** the error names `MOCK_DATA` and is reported ahead of the `GRPC_PORT` error
- **VERIFIED BY**: `gateway` `internal/config` `TestStrictEnvRefusesMockDataFirst`

#### Scenario: An environment outside both sets fails at load
- **WHEN** config loads with `ENV=dev`, `GRPC_PORT=8080` and `JWKS_URL` set, once with `GRPC_REFLECTION_ENABLED=true` and once with `GRPC_REFLECTION_ENABLED=false`
- **THEN** each `Load` returns an error naming `ENV`
- **VERIFIED BY**: `gateway` `internal/config` `TestEnvOutsideBothSetsFailsAtLoad`

#### Scenario: An undeclared mock adapter fails boot locally
- **WHEN** `Run` starts with `ENV=local` and `MOCK_DATA=payments`
- **THEN** `Run` returns an error naming `payments` within 2 s and the listen port accepts no connection
- **VERIFIED BY**: `gateway` `internal/app` `TestUnknownMockAdapterFailsBoot`

### Requirement: The eval upstream address is required

`internal/config` SHALL declare `UPSTREAM_EVAL_ADDR` (`eval` gRPC port `50067`) for `eval`'s `LabelingService`, `EvalAdminService` and `FeedbackService`. The key SHALL be required in every `ENV`: an empty value SHALL be refused naming the key, with no default substituted and no disabled mode. `.env.example` SHALL list it, and the gateway service in `infra/compose/services.yaml` SHALL set it.

#### Scenario: An empty eval address is rejected
- **WHEN** config loads with `UPSTREAM_EVAL_ADDR` set to the empty string
- **THEN** `Load` returns an error naming `UPSTREAM_EVAL_ADDR`
- **VERIFIED BY**: `gateway` `internal/config` `TestLoadRefusesEmptyUpstreamAddr`

#### Scenario: The eval address is listed in the env example
- **WHEN** the declared env keys of Settings and the keys of `.env.example` are compared
- **THEN** both contain `UPSTREAM_EVAL_ADDR` and the sets are equal
- **VERIFIED BY**: `gateway` `internal/config` `TestEvalAddrListedInEnvExample_gatewayServiceRuntime_EnvExampleListsIt`

#### Scenario: The eval address is set in the compose file
- **WHEN** the gateway service block in `infra/compose/services.yaml` is read
- **THEN** it sets `UPSTREAM_EVAL_ADDR` to the `eval` service address on port 50067
- **VERIFIED BY**: `e2e/tests/e2e/features/ops/eval_labeling.feature` `Labeling UI: A labeler works through the queue in the browser` (the stack starts and an eval route answers)

### Requirement: gateway is a unit of the root module with the ADR-0016 layout

`edge/gateway` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). `cmd/server/main.go` SHALL only load `internal/config` settings and call `internal/app.Run(ctx, settings)`. The root `Makefile` SHALL run its gate with `UNIT=edge/gateway` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. The binary SHALL NOT import a test fake, a no-op publisher or an in-memory stand-in for a dependency. `infra/docker/go.Dockerfile` SHALL build the image.

#### Scenario: The runtime binary does not import a fake
- **WHEN** the dependency graph of `./cmd/server` is listed
- **THEN** it contains no package whose path ends in `test`, `fake` or `noop`
- **VERIFIED BY**: `gateway` `internal/app` `TestRuntimeDoesNotImportFakes`

#### Scenario: The Makefile uses the shared targets
- **WHEN** the files of `gateway` are listed and `make help` is run at the repository root
- **THEN** `gateway` has no `Makefile`, `make/` or `.golangci.yml`, and the output lists `check`, `lint`, `test`, `check-env` and `docker`
- **VERIFIED BY**: `gateway` `internal/app` `TestMakefileIncludesSharedTargets`

### Requirement: The gateway forwards only listed metadata of a refusal

The gateway SHALL drop the metadata of every upstream `ErrorInfo`, except the keys on an explicit list of domain, reason and key, and only when the upstream code is `FAILED_PRECONDITION`. The list SHALL hold `order` / `FLASH_BUYER_LIMIT` / `allowed` and nothing else.

#### Scenario: Flash buyer limit: The allowed number reaches the browser
- **WHEN** `order` refuses a checkout with `FAILED_PRECONDITION`, reason `FLASH_BUYER_LIMIT` and the metadata `allowed` = `2`
- **THEN** the client gets domain, reason and `allowed` = `2`
- **VERIFIED BY**: `edge/gateway/internal/edge/error_info_forward_test.go` `TestTheAllowedNumberOfTheFlashLimitReachesTheClient`

#### Scenario: Flash buyer limit: Unlisted metadata is dropped
- **WHEN** an upstream sends another key with that reason, the key `allowed` with another reason or another domain, or the listed one with another code such as `UNAVAILABLE`
- **THEN** the client gets domain and reason without that metadata
- **VERIFIED BY**: `edge/gateway/internal/edge/error_info_forward_test.go` `TestUnlistedMetadataOfARefusalIsDropped`

### Requirement: The chat feed always runs and never decides readiness

`app.Run` SHALL start the chat feed in every `ENV`. It SHALL read `CHAT_EVENTS_TOPIC` (default `chat.events`) without a
consumer group, so that every replica reads every partition, and SHALL start at the end of the topic. It SHALL NOT register a
health check: a gateway that cannot read the topic starts, stays as ready as it is without the feed, and keeps its rooms open.
It SHALL report `gateway_chat_feed_up`, `gateway_chat_feed_lag` and `gateway_chat_feed_skipped`.

#### Scenario: Old messages are not replayed at start
- **WHEN** a message event is on the topic before the feed starts, and further ones are published after it
- **THEN** the later ones are delivered and the old one never is
- **VERIFIED BY**: `edge/gateway/internal/chatfeed/feed_test.go` `TestOldMessagesAreNotReplayedAtStart`

#### Scenario: The feed creates no consumer group
- **WHEN** the feed has delivered a message from a real broker
- **THEN** the broker lists no consumer group
- **VERIFIED BY**: `edge/gateway/internal/chatfeed/feed_test.go` `TestFeedCreatesNoConsumerGroup`

#### Scenario: A broker outage keeps readiness and the rooms
- **WHEN** a gateway is ready and the broker then stops
- **THEN** the gateway stays ready, and a participant can still open the live room of a thread
- **VERIFIED BY**: `edge/gateway/internal/app/chat_feed_test.go` `TestBrokerOutageKeepsReadinessAndRooms`

#### Scenario: The gauges follow the broker
- **WHEN** the feed runs against a reachable broker that then stops
- **THEN** `gateway_chat_feed_up` reads 1 and, within 15 s of the stop, 0
- **VERIFIED BY**: `edge/gateway/internal/chatfeed/feed_test.go` `TestGaugesFollowTheBroker`

#### Scenario: The topic is a setting
- **WHEN** config loads without `CHAT_EVENTS_TOPIC`, then with `CHAT_EVENTS_TOPIC=chat.custom`
- **THEN** the topic is `chat.events`, then `chat.custom`
- **VERIFIED BY**: `edge/gateway/internal/config/config_test.go` `TestChatEventsTopic`
