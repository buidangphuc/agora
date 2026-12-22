# edge-stream-and-http-policy Specification

## Purpose
Defines what `team-gateway` enforces on Connect streams and on its plain-HTTP routes (request id, fail-closed tokens,
admin policy, rate limits, size caps), how it forwards AI generation calls, when it serves gRPC reflection, and how
quickly it recovers after an upstream restart.

## Requirements

### Requirement: Streams get the same edge policy as unary calls

For every Connect streaming procedure the gateway routes (today `ChatService/StreamChat`), `team-gateway` SHALL:
- validate or mint the request id, and return it in the `X-Request-Id` response header;
- refuse a presented but invalid bearer token with the Connect error code `unauthenticated` before any upstream call,
  never downgrading it to anonymous (a Connect stream reports its error in the end-of-stream message, so the HTTP status
  is 200);
- apply the edge admin procedure policy;
- charge the caller's per-identity rate-limit bucket, the same bucket unary calls use, and refuse with
  `resource_exhausted` when it is empty;
- write one `edge.request` log line per authenticated stream with the procedure, principal, final code, latency and
  request id.

A stream request larger than `STREAM_MAX_REQUEST_BYTES` (default 16384) SHALL be refused with `resource_exhausted`
without reaching the upstream. The cap applies to every `ChatService` procedure the gateway serves.

#### Scenario: An invalid token on a stream is refused

- **WHEN** a client calls `StreamChat` through the gateway with a bearer token whose signature is invalid
- **THEN** the stream ends with the Connect error code `unauthenticated` and no chat message is streamed
- **VERIFIED BY**: `team-gateway/internal/edge/edge_residuals_test.go` `TestStreamInvalidTokenIsUnauthenticatedWithNoUpstreamCall`

#### Scenario: A stream echoes the request id

- **WHEN** a logged-in buyer calls `StreamChat` through the gateway with `X-Request-Id` "e2e-stream-<random>"
- **THEN** the stream completes and the response carries `X-Request-Id` "e2e-stream-<random>"
- **VERIFIED BY**: `team-gateway/internal/edge/edge_residuals_test.go` `TestStreamEchoesRequestIDAndLogsOnce`

#### Scenario: Streams are rate limited per caller

- **WHEN** one freshly registered buyer opens more `StreamChat` calls at once than the gateway's rate-limit burst
- **THEN** at least one of them fails with `resource_exhausted`, and a different buyer's `StreamChat` call made right
  after succeeds
- **VERIFIED BY**: `team-gateway/internal/edge/edge_residuals_test.go` `TestStreamPastBurstIsResourceExhausted`, `team-gateway/internal/edge/limit_client_ip_test.go` `TestAuthenticatedLimitKeyedByUserNotIP`

#### Scenario: An oversized stream request is refused

- **WHEN** a logged-in buyer calls `StreamChat` with a 20 000-byte message
- **THEN** the call fails with `resource_exhausted`
- **VERIFIED BY**: `team-gateway/internal/edge/edge_residuals_test.go` `TestStreamOversizedRequestIsResourceExhausted`, `team-gateway/internal/edge/read_cap_test.go` `TestChatKeepsStreamMaxBytesWhileOthersGetDefaultCap`

### Requirement: The tracking collector is rate limited

`POST /api/track` SHALL charge a per-visitor bucket (`TRACK_RATE_LIMIT_RPS`, `TRACK_RATE_LIMIT_BURST`; defaults 5 and 20)
keyed by the verified user, or by the client IP for anonymous visitors. It SHALL answer HTTP 429 when the bucket is
empty, without producing any event of that request to `analytics.events`. It SHALL echo a validated `X-Request-Id`.
`/api/admin/metrics` SHALL charge the caller's ordinary per-identity bucket. Both routes SHALL write one `edge.request`
log line per request.

#### Scenario: A beacon flood is throttled

- **WHEN** one anonymous visitor sends 40 `POST /api/track` batches back to back, each with one event carrying a unique
  marker
- **THEN** some requests answer HTTP 429, and none of the markers of the 429 requests reach `analytics.events`
- **VERIFIED BY**: `team-gateway/internal/edge/edge_residuals_test.go` `TestTrackFloodGets429AndProducesNothingForThem`

#### Scenario: The collector echoes the request id

- **WHEN** a visitor sends one valid `POST /api/track` batch with `X-Request-Id` "e2e-track-<random>"
- **THEN** the response is accepted and carries `X-Request-Id` "e2e-track-<random>"
- **VERIFIED BY**: `team-gateway/internal/edge/edge_residuals_test.go` `TestTrackEchoesRequestID`

### Requirement: AI generation calls are sent once with their own deadline

`team-gateway` SHALL forward `AIService/MagicListing`, `AIService/ChatCopilot`, `AIService/SummarizeReviews` and
`AIService/ShoppingAssistant` exactly once, never retrying on `unavailable`, with the deadline
`AI_CALL_TIMEOUT_SECONDS` (default 30) instead of the read deadline. The `edge.request` log line SHALL carry the number
of upstream attempts.

#### Scenario: A generation call is not retried when team-ai is down

- **WHEN** team-ai is stopped and a logged-in seller calls `MagicListing` through the gateway with `X-Request-Id`
  "e2e-ai-<random>"
- **THEN** the call fails with `unavailable`, and the gateway's `edge.request` log line for "e2e-ai-<random>" reports
  one upstream attempt
- **VERIFIED BY**: `team-gateway/internal/edge/edge_residuals_test.go` `TestMagicListingIsSentOnceAndLogsAttempts`

### Requirement: Edge reflection is off unless enabled, and never in staging or production

`team-gateway` SHALL serve gRPC reflection only when `GRPC_REFLECTION_ENABLED=true` (default `false`). It SHALL refuse to start with `GRPC_REFLECTION_ENABLED=true` unless `ENV` is `local` or `test`, so that staging, production and any other value are refused, exiting non-zero with a message naming the setting. A `EDGE_REFLECTION_ENABLED` variable left in an environment SHALL be ignored and SHALL NOT enable reflection.

#### Scenario: Reflection is not served by default

- **WHEN** a client posts a reflection request to `/grpc.reflection.v1.ServerReflection/ServerReflectionInfo` on a
  gateway started with `GRPC_REFLECTION_ENABLED` unset
- **THEN** the gateway answers HTTP 404
- **VERIFIED BY**: team-gateway `internal/edge` `TestReflectionNotServedByDefault`

#### Scenario: The gateway refuses reflection in production

- **WHEN** the team-gateway image is started with `ENV=production` and `GRPC_REFLECTION_ENABLED=true`
- **THEN** the process exits non-zero and its log names `GRPC_REFLECTION_ENABLED`
- **VERIFIED BY**: team-gateway `internal/config` `TestStrictEnvRefusesReflection`

#### Scenario: Reflection is served locally when enabled

- **WHEN** the gateway starts with `ENV=local` and `GRPC_REFLECTION_ENABLED=true` and a client posts a reflection request
- **THEN** the gateway answers a status other than 404
- **VERIFIED BY**: team-gateway `internal/edge` `TestReflectionServedWhenEnabledLocally`

#### Scenario: A retired reflection key does not enable reflection

- **WHEN** the gateway starts with `ENV=local` and only `EDGE_REFLECTION_ENABLED=true` set
- **THEN** a reflection request is answered HTTP 404
- **VERIFIED BY**: team-gateway `internal/config` `TestRetiredReflectionKeyIsIgnored`

### Requirement: The edge recovers quickly after an upstream restart

After an upstream service is recreated with a new address and reports ready, `team-gateway` SHALL route calls to it
again within 5 seconds, without being restarted itself. The reconnect delay SHALL be bounded by `DIAL_TIMEOUT_SECONDS`.

#### Scenario: A recreated upstream is reachable again within seconds

- **WHEN** the team-payment container is recreated and its gRPC port answers
- **THEN** within 5 seconds a seller's `GetWalletBalance` through the gateway succeeds, and it keeps succeeding on 3
  consecutive calls

### Requirement: A stream ends when its token expires or its session is revoked

For every Connect server stream the gateway routes (today `ChatService/StreamChat`), `team-gateway` SHALL end the stream
with the Connect error code `unauthenticated` when the bearer token's `exp` passes while the stream is open. It SHALL also
end it with `unauthenticated`, within `STREAM_REVOCATION_CHECK_SECONDS` (default 5) after the session appears in the
gateway's in-memory revocation denylist, when the token's session is revoked while the stream is open. Ending the stream
SHALL also cancel the upstream call. A stream that finishes before either event SHALL be unaffected. The check uses only
the token and the denylist the gateway already holds; if the denylist source is unavailable only the expiry is
enforced.

#### Scenario: A stream is ended when its token expires

- **WHEN** a logged-in buyer whose token expires in about 3 seconds opens a `StreamChat` the model provider holds open
- **THEN** the stream ends with the Connect error code `unauthenticated` about when the token expires, not after the
  provider answers
- **VERIFIED BY**: `team-gateway/internal/edge/stream_lifetime_test.go` `TestStreamEndsUnauthenticatedWhenTokenExpires`

#### Scenario: A stream is ended when its session is revoked

- **WHEN** a logged-in buyer opens a `StreamChat` the model provider holds open on a gateway that checks revocation
  every second, then revokes that session through `RevokeSession`
- **THEN** the stream ends with the Connect error code `unauthenticated` within 4 seconds of the revoke, before the
  provider's own timeouts end it

#### Scenario: A stream that finishes before expiry is unaffected

- **WHEN** a logged-in buyer whose token expires in about 60 seconds calls `StreamChat` and the provider answers at once
- **THEN** the stream completes with chat text and no error
- **VERIFIED BY**: `team-gateway/internal/edge/stream_lifetime_test.go` `TestStreamFinishingBeforeExpiryIsUnaffected`

### Requirement: An SSE connection ends when its token expires or its session is revoked

For every `/api/events/live` connection to a room that requires a credential (`user:*`, `chat:*`, `ops:*`),
`team-gateway` SHALL end the response when the credential's `exp` passes while the connection is open, and within
`STREAM_REVOCATION_CHECK_SECONDS` (default 5) after the token's session appears in the gateway's in-memory revocation
denylist. Ending SHALL write one final SSE event named `unauthenticated` (data carries `code` `unauthenticated` and a
`reason` of `token_expired` or `session_revoked`), then close the response, which releases the broker subscription so
nothing more is streamed. A connection the client closes first SHALL get no final event. Public rooms (`global`,
`listing:*`) and requests without a credential SHALL be unchanged. A reconnect with the expired or revoked token SHALL
be refused with HTTP 401 at open.

#### Scenario: An SSE connection is ended when its token expires

- **WHEN** a logged-in buyer whose token expires in about 3 seconds opens `/api/events/live` for their own `user:{id}` room
- **THEN** the gateway sends an `unauthenticated` event about when the token expires and closes the connection
- **VERIFIED BY**: `team-gateway/internal/edge/sse_lifetime_test.go` `TestSSEEndsWithUnauthenticatedWhenTokenExpires`

#### Scenario: An SSE connection is ended when its session is revoked

- **WHEN** a logged-in buyer opens `/api/events/live` for their own `user:{id}` room on a gateway that checks revocation
  every second, then revokes that session through `RevokeSession`
- **THEN** the gateway sends an `unauthenticated` event and closes the connection within 4 seconds of the revoke

#### Scenario: A public SSE room is unaffected by token expiry

- **WHEN** a client opens `/api/events/live` for a public `listing:{id}` room with no credential and stays connected
  past the time a 3 second token would have expired
- **THEN** the connection is still open and receives no `unauthenticated` event
- **VERIFIED BY**: `team-gateway/internal/edge/sse_lifetime_test.go` `TestSSEPublicRoomIsNotCut`
