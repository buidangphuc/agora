# edge-stream-and-http-policy Specification

## Purpose
Defines what `gateway` enforces on Connect streams and on its plain-HTTP routes (request id, fail-closed tokens,
admin policy, rate limits, size caps), how it forwards AI generation calls, when it serves gRPC reflection, and how
quickly it recovers after an upstream restart.

## Requirements

### Requirement: Streams get the same edge policy as unary calls

For every Connect streaming procedure the gateway routes (today `ChatService/StreamChat`), `gateway` SHALL:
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
- **VERIFIED BY**: `edge/gateway/internal/edge/edge_residuals_test.go` `TestStreamInvalidTokenIsUnauthenticatedWithNoUpstreamCall`

#### Scenario: A stream echoes the request id

- **WHEN** a logged-in buyer calls `StreamChat` through the gateway with `X-Request-Id` "e2e-stream-<random>"
- **THEN** the stream completes and the response carries `X-Request-Id` "e2e-stream-<random>"
- **VERIFIED BY**: `edge/gateway/internal/edge/edge_residuals_test.go` `TestStreamEchoesRequestIDAndLogsOnce`

#### Scenario: Streams are rate limited per caller

- **WHEN** one freshly registered buyer opens more `StreamChat` calls at once than the gateway's rate-limit burst
- **THEN** at least one of them fails with `resource_exhausted`, and a different buyer's `StreamChat` call made right
  after succeeds
- **VERIFIED BY**: `edge/gateway/internal/edge/edge_residuals_test.go` `TestStreamPastBurstIsResourceExhausted`, `edge/gateway/internal/edge/limit_client_ip_test.go` `TestAuthenticatedLimitKeyedByUserNotIP`

#### Scenario: An oversized stream request is refused

- **WHEN** a logged-in buyer calls `StreamChat` with a 20 000-byte message
- **THEN** the call fails with `resource_exhausted`
- **VERIFIED BY**: `edge/gateway/internal/edge/edge_residuals_test.go` `TestStreamOversizedRequestIsResourceExhausted`, `edge/gateway/internal/edge/read_cap_test.go` `TestChatKeepsStreamMaxBytesWhileOthersGetDefaultCap`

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
- **VERIFIED BY**: `edge/gateway/internal/edge/edge_residuals_test.go` `TestTrackFloodGets429AndProducesNothingForThem`

#### Scenario: The collector echoes the request id

- **WHEN** a visitor sends one valid `POST /api/track` batch with `X-Request-Id` "e2e-track-<random>"
- **THEN** the response is accepted and carries `X-Request-Id` "e2e-track-<random>"
- **VERIFIED BY**: `edge/gateway/internal/edge/edge_residuals_test.go` `TestTrackEchoesRequestID`

### Requirement: AI generation calls are sent once with their own deadline

`gateway` SHALL forward `AIService/MagicListing`, `AIService/ChatCopilot`, `AIService/SummarizeReviews` and
`AIService/ShoppingAssistant` exactly once, never retrying on `unavailable`, with the deadline
`AI_CALL_TIMEOUT_SECONDS` (default 30) instead of the read deadline. The `edge.request` log line SHALL carry the number
of upstream attempts.

#### Scenario: A generation call is not retried when ai is down

- **WHEN** ai is stopped and a logged-in seller calls `MagicListing` through the gateway with `X-Request-Id`
  "e2e-ai-<random>"
- **THEN** the call fails with `unavailable`, and the gateway's `edge.request` log line for "e2e-ai-<random>" reports
  one upstream attempt
- **VERIFIED BY**: `edge/gateway/internal/edge/edge_residuals_test.go` `TestMagicListingIsSentOnceAndLogsAttempts`

### Requirement: Edge reflection is off unless enabled, and never in staging or production

`gateway` SHALL serve gRPC reflection only when `GRPC_REFLECTION_ENABLED=true` (default `false`). It SHALL refuse to start with `GRPC_REFLECTION_ENABLED=true` unless `ENV` is `local` or `test`, so that staging, production and any other value are refused, exiting non-zero with a message naming the setting. A `EDGE_REFLECTION_ENABLED` variable left in an environment SHALL be ignored and SHALL NOT enable reflection.

#### Scenario: Reflection is not served by default

- **WHEN** a client posts a reflection request to `/grpc.reflection.v1.ServerReflection/ServerReflectionInfo` on a
  gateway started with `GRPC_REFLECTION_ENABLED` unset
- **THEN** the gateway answers HTTP 404
- **VERIFIED BY**: `gateway` `internal/edge` `TestReflectionNotServedByDefault`

#### Scenario: The gateway refuses reflection in production

- **WHEN** the `gateway` image is started with `ENV=production` and `GRPC_REFLECTION_ENABLED=true`
- **THEN** the process exits non-zero and its log names `GRPC_REFLECTION_ENABLED`
- **VERIFIED BY**: `edge/gateway/internal/config/config_test.go` `TestStrictEnvRefusesReflection`; `edge/gateway/cmd/server/main_test.go` `TestServerExitsNonZeroOnRefusedConfig`

#### Scenario: Reflection is served locally when enabled

- **WHEN** the gateway starts with `ENV=local` and `GRPC_REFLECTION_ENABLED=true` and a client posts a reflection request
- **THEN** the gateway answers a status other than 404
- **VERIFIED BY**: `gateway` `internal/edge` `TestReflectionServedWhenEnabledLocally`

#### Scenario: A retired reflection key does not enable reflection

- **WHEN** the gateway starts with `ENV=local` and only `EDGE_REFLECTION_ENABLED=true` set
- **THEN** a reflection request is answered HTTP 404
- **VERIFIED BY**: `gateway` `internal/config` `TestRetiredReflectionKeyIsIgnored`

### Requirement: The edge recovers quickly after an upstream restart

After an upstream service is recreated with a new address and reports ready, `gateway` SHALL route calls to it
again within 5 seconds, without being restarted itself. The reconnect delay SHALL be bounded by `DIAL_TIMEOUT_SECONDS`.

#### Scenario: A recreated upstream is reachable again within seconds

- **WHEN** the `payment` container is recreated and its gRPC port answers
- **THEN** within 5 seconds a seller's `GetWalletBalance` through the gateway succeeds, and it keeps succeeding on 3
  consecutive calls

### Requirement: A stream ends when its token expires or its session is revoked

For every Connect server stream the gateway routes (today `ChatService/StreamChat`), `gateway` SHALL end the stream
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
- **VERIFIED BY**: `edge/gateway/internal/edge/stream_lifetime_test.go` `TestStreamEndsUnauthenticatedWhenTokenExpires`

#### Scenario: A stream is ended when its session is revoked

- **WHEN** a logged-in buyer opens a `StreamChat` the model provider holds open on a gateway that checks revocation
  every second, then revokes that session through `RevokeSession`
- **THEN** the stream ends with the Connect error code `unauthenticated` within 4 seconds of the revoke, before the
  provider's own timeouts end it

#### Scenario: A stream that finishes before expiry is unaffected

- **WHEN** a logged-in buyer whose token expires in about 60 seconds calls `StreamChat` and the provider answers at once
- **THEN** the stream completes with chat text and no error
- **VERIFIED BY**: `edge/gateway/internal/edge/stream_lifetime_test.go` `TestStreamFinishingBeforeExpiryIsUnaffected`

### Requirement: An SSE connection ends when its token expires or its session is revoked

For every `/api/events/live` connection to a room that requires a credential (`user:*`, `chat:*`, `ops:*`),
`gateway` SHALL end the response when the credential's `exp` passes while the connection is open, and within
`STREAM_REVOCATION_CHECK_SECONDS` (default 5) after the token's session appears in the gateway's in-memory revocation
denylist. Ending SHALL write one final SSE event named `unauthenticated` (data carries `code` `unauthenticated` and a
`reason` of `token_expired` or `session_revoked`), then close the response, which releases the broker subscription so
nothing more is streamed. A connection the client closes first SHALL get no final event. Public rooms (`global`,
`listing:*`) and requests without a credential SHALL be unchanged. A reconnect with the expired or revoked token SHALL
be refused with HTTP 401 at open.

#### Scenario: An SSE connection is ended when its token expires

- **WHEN** a logged-in buyer whose token expires in about 3 seconds opens `/api/events/live` for their own `user:{id}` room
- **THEN** the gateway sends an `unauthenticated` event about when the token expires and closes the connection
- **VERIFIED BY**: `edge/gateway/internal/edge/sse_lifetime_test.go` `TestSSEEndsWithUnauthenticatedWhenTokenExpires`

#### Scenario: An SSE connection is ended when its session is revoked

- **WHEN** a logged-in buyer opens `/api/events/live` for their own `user:{id}` room on a gateway that checks revocation
  every second, then revokes that session through `RevokeSession`
- **THEN** the gateway sends an `unauthenticated` event and closes the connection within 4 seconds of the revoke

#### Scenario: A public SSE room is unaffected by token expiry

- **WHEN** a client opens `/api/events/live` for a public `listing:{id}` room with no credential and stays connected
  past the time a 3 second token would have expired
- **THEN** the connection is still open and receives no `unauthenticated` event
- **VERIFIED BY**: `edge/gateway/internal/edge/sse_lifetime_test.go` `TestSSEPublicRoomIsNotCut`

### Requirement: Anonymous callers are limited by the trusted-proxy client IP on every path

For every Connect unary call, Connect stream and plain-HTTP route that charges the per-identity bucket, `gateway` SHALL key the bucket of an anonymous caller by the client IP the edge resolved for the request (the `X-Forwarded-For` entry honoured only when the socket peer is listed in `TRUSTED_PROXIES`, otherwise the socket peer address), never by the raw socket peer. An authenticated caller SHALL keep a bucket keyed by user id whatever the IP. The IP SHALL be taken from the same client context the edge stamps on the call and logs, so the limiter, the `edge.request` line and the forwarded audit context agree.

#### Scenario: Anonymous callers behind one trusted proxy get separate buckets
- **WHEN** the socket peer is a `TRUSTED_PROXIES` address and anonymous client A (`X-Forwarded-For: 203.0.113.9`) sends 41 unary calls at once against `RATE_LIMIT_BURST` 40, then anonymous client B (`X-Forwarded-For: 203.0.113.10`) sends one call
- **THEN** A's calls 1 to 40 are forwarded, A's call 41 is answered `resource_exhausted`, and B's call is forwarded
- **VERIFIED BY**: `gateway` `internal/edge` `TestAnonymousUnaryLimitKeyedByForwardedClientIP`

#### Scenario: An anonymous stream is limited by the forwarded client IP
- **WHEN** the socket peer is a trusted proxy and anonymous client A opens more `StreamChat`-style streams at once than the burst, then client B opens one
- **THEN** at least one of A's streams ends with `resource_exhausted` and B's stream is served
- **VERIFIED BY**: `gateway` `internal/edge` `TestAnonymousStreamLimitKeyedByForwardedClientIP`

#### Scenario: A forwarded address from an untrusted peer is ignored (permission)
- **WHEN** a peer that is not in `TRUSTED_PROXIES` sends anonymous calls with a different `X-Forwarded-For` value on each call
- **THEN** every call is charged to the one bucket of the peer's own address and the 41st call is answered `resource_exhausted`
- **VERIFIED BY**: `gateway` `internal/edge` `TestAnonymousLimitIgnoresForwardedForFromUntrustedPeer`

#### Scenario: A trusted proxy that forwards no client IP falls back to its own address (boundary)
- **WHEN** a trusted peer sends anonymous calls with no `X-Forwarded-For`
- **THEN** the calls are charged to the bucket of the peer address, as before
- **VERIFIED BY**: `gateway` `internal/edge` `TestAnonymousLimitFallsBackToPeerWithoutForwardedFor`

#### Scenario: An authenticated caller is limited by user id, not by IP
- **WHEN** one signed-in user sends calls from two different forwarded client IPs and a second user sends from the first user's IP
- **THEN** the first user's calls share one bucket across both IPs and the second user's bucket is untouched
- **VERIFIED BY**: `gateway` `internal/edge` `TestAuthenticatedLimitKeyedByUserNotIP`

#### Scenario: The existing anonymous bucket behaviour is unchanged for direct callers
- **WHEN** one anonymous client IP sends 41 `RefreshSession` calls at once with no proxy in front
- **THEN** calls 1 to 40 are forwarded and call 41 is answered `resource_exhausted`
- **VERIFIED BY**: `gateway` `internal/edge` `TestRefreshSessionAnonymousRateLimited`

### Requirement: Every service has a request size cap and the server closes idle connections

`gateway` SHALL refuse a request message larger than 4 MiB (4 194 304 bytes) to any non-chat service with the Connect error code `resource_exhausted` before any upstream call, matching the upstream gRPC receive limit; `ChatService` SHALL keep its `STREAM_MAX_REQUEST_BYTES` cap (default 16384). The HTTP server SHALL set `IdleTimeout` to 120 seconds, SHALL keep `ReadHeaderTimeout` at 10 seconds, and SHALL NOT set a server-wide `ReadTimeout` or `WriteTimeout`, because either would cut `StreamChat` and `/api/events/live`. Both values are constants: no new environment key is declared and `.env.example` still lists exactly the declared keys.

#### Scenario: An oversized request to a public unary RPC is refused
- **WHEN** an anonymous caller posts a 4 MiB + 1 byte message to a public unary RPC such as `SearchService/Search`
- **THEN** the call fails with `resource_exhausted` and the upstream receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestOversizedUnaryRequestRefusedBeforeUpstream`

#### Scenario: A request at the cap is forwarded (boundary)
- **WHEN** a caller posts a message of exactly 4 194 304 bytes to a unary RPC
- **THEN** the gateway forwards it to the upstream
- **VERIFIED BY**: `gateway` `internal/edge` `TestUnaryRequestAtCapIsForwarded`

#### Scenario: Chat keeps its smaller cap
- **WHEN** a logged-in buyer calls a `ChatService` procedure with a 20 000-byte message and another service with a 20 000-byte message
- **THEN** the chat call fails with `resource_exhausted` and the other call is forwarded
- **VERIFIED BY**: `gateway` `internal/edge` `TestChatKeepsStreamMaxBytesWhileOthersGetDefaultCap`

#### Scenario: Every registered handler has a read cap
- **WHEN** the edge registers its Connect handlers
- **THEN** each registered service path refuses a message over its cap, and no handler allows an unbounded size
- **VERIFIED BY**: `gateway` `internal/edge` `TestEveryServiceHandlerHasReadCap`

#### Scenario: The server times out idle connections but never a stream
- **WHEN** the HTTP server is constructed
- **THEN** `IdleTimeout` is 120 s, `ReadHeaderTimeout` is 10 s, `ReadTimeout` and `WriteTimeout` are 0, and a stream that stays open longer than `IdleTimeout` is not closed by it
- **VERIFIED BY**: `gateway` `internal/app` `TestServerTimeoutsAreIdleOnlyAndNeverCutStreams`

#### Scenario: Settings still list exactly the declared keys
- **WHEN** the declared env keys are compared with `.env.example`
- **THEN** they are the same set and neither the cap nor the idle timeout appears as a key
- **VERIFIED BY**: `gateway` `internal/config` `TestEnvExampleInSync`

### Requirement: The live events route gets the plain-HTTP edge policy

`GET /api/events/live` SHALL be wrapped like the other plain-HTTP routes: it SHALL charge the caller's per-identity bucket on open (anonymous callers by the trusted-proxy client IP) and answer HTTP 429 without subscribing when the bucket is empty, SHALL validate or mint and echo `X-Request-Id`, and SHALL write one `edge.request` log line per connection when it ends, carrying the route, principal, final status, duration and request id. The wrap SHALL keep response flushing working so events stream as before, and the credential, room and expiry rules of the SSE requirement are unchanged. A per-connection concurrent cap is not part of this requirement.

#### Scenario: A flood of anonymous opens is throttled
- **WHEN** one anonymous client IP opens 60 `/api/events/live?room=global` connections back to back against `RATE_LIMIT_BURST` 40
- **THEN** the first 40 are served and the later ones are answered HTTP 429, and the broker holds no subscription for the refused ones
- **VERIFIED BY**: `gateway` `internal/edge` `TestSSEOpenIsRateLimitedPerClientIP`

#### Scenario: A refused open leaves no room behind
- **WHEN** an anonymous client whose bucket is empty requests `room=listing:never-seen-before`
- **THEN** the answer is HTTP 429 and the broker has no entry for that room
- **VERIFIED BY**: `gateway` `internal/edge` `TestSSERefusedOpenCreatesNoRoom`

#### Scenario: A connection logs one edge.request line and echoes the request id
- **WHEN** a client opens `/api/events/live?room=global` with `X-Request-Id` "sse-req-1" and then closes it
- **THEN** the response carries `X-Request-Id` "sse-req-1" and exactly one `edge.request` line with that id is written after the close
- **VERIFIED BY**: `gateway` `internal/edge` `TestSSEWritesOneEdgeRequestLineAtClose`

#### Scenario: Events still stream through the wrapper
- **WHEN** a client holds an open public-room connection and the broker publishes an event to the room
- **THEN** the client receives the event without waiting for the connection to close
- **VERIFIED BY**: `gateway` `internal/edge` `TestSSEStillFlushesThroughEdgeWrapper`

#### Scenario: Credential rules are unchanged (permission)
- **WHEN** an anonymous client requests `room=user:<other id>` and a signed-in user requests another user's room
- **THEN** both are refused exactly as before, and a public room stays open past token expiry
- **VERIFIED BY**: `gateway` `internal/edge` `TestSSEPublicRoomsAndRoomAuthorizationUnchanged`

### Requirement: The live room of a chat thread is open to its two participants only

`gateway` SHALL open an `/api/events/live` room `chat:<thread id>` only for the buyer or the seller of that thread. After the
credential checks and before it subscribes, it SHALL ask the chat service once, with `GetThreadMessages` as the caller, and
SHALL discard the returned content. A refusal and an unknown thread SHALL give the same HTTP 403 answer. Any other failure
SHALL give HTTP 503 and one `edge.upstream_error` log line with the request id and the
upstream code, and without the thread id or the user id. A scope, `admin` included, SHALL NOT open a room. The check runs at open only, because the
participants of a thread never change; an open connection still ends when its token expires or its session is revoked.

#### Scenario: A stranger cannot open the live room of a thread
- **WHEN** a signed-in buyer who is not in the thread requests `/api/events/live?room=chat:<thread id>`, and the buyer and the seller of the thread request the same room
- **THEN** the stranger gets HTTP 403 and no event, and the buyer and the seller each get the `connected` event

#### Scenario: The gateway asks chat once, as the caller
- **WHEN** a participant opens the room with an `Authorization` header, and again with only the `session` cookie
- **THEN** each open makes one `GetThreadMessages` call with the thread id, page size 1, the request id and that participant as the principal, and no message content reaches the stream
- **VERIFIED BY**: `edge/gateway/internal/edge/sse_chat_room_test.go` `TestSSEChatRoomAsksChatOnceAsTheCaller`

#### Scenario: A refusal does not tell whether the thread exists
- **WHEN** a signed-in stranger requests the room of another pair's thread, and the room of a thread that does not exist
- **THEN** both answers are HTTP 403 with the same body
- **VERIFIED BY**: `edge/gateway/internal/edge/sse_chat_room_test.go` `TestSSEChatRoomRefusalDoesNotTellWhetherTheThreadExists`, `edge/gateway/internal/edge/realtime_test.go` `TestSSERoomAuthorization`

#### Scenario: The room stays closed when chat cannot answer
- **WHEN** a participant requests the room while the chat service is unavailable, does not answer in time or fails
- **THEN** the gateway answers HTTP 503 without upstream detail and the broker holds no entry for that room
- **VERIFIED BY**: `edge/gateway/internal/edge/sse_chat_room_test.go` `TestSSEChatRoomFailsClosedWhenChatIsDown`, `edge/gateway/internal/edge/sse_edge_test.go` `TestSSERefusedChatRoomIsNeverCreated`

#### Scenario: A failed check logs the upstream code
- **WHEN** chat answers the check with `Internal`, `Unauthenticated` or `DeadlineExceeded`, with a message that names the thread and the user
- **THEN** the gateway log has an `edge.upstream_error` line with the request id and that code, no line holds the thread id or the user id, and a refusal writes no such line
- **VERIFIED BY**: `edge/gateway/internal/edge/sse_edge_test.go` `TestSSEChatRoomFailureLogsTheUpstreamCode`

#### Scenario: No call is made per event
- **WHEN** a participant holds an open room while 100 events are broadcast to it
- **THEN** chat has received exactly one call
- **VERIFIED BY**: `edge/gateway/internal/edge/sse_chat_room_test.go` `TestSSERoomsMakeNoChatCallPerEvent`

#### Scenario: Other rooms and refused credentials never reach chat
- **WHEN** clients open a `global`, `listing:`, `user:` and `ops:` room, and an anonymous client and one with an invalid token request a chat room
- **THEN** chat receives no call, and the two chat requests are answered HTTP 401
- **VERIFIED BY**: `edge/gateway/internal/edge/sse_chat_room_test.go` `TestSSEOtherRoomsNeverAskChat`

### Requirement: A stream whose upstream goes silent is ended

While `gateway` relays `ChatService/StreamChat` it SHALL wait at most 45 seconds for each upstream message. When that time
passes it SHALL cancel the upstream call and end the stream with `deadline_exceeded`. The time spent sending to the client
SHALL NOT count, and the total length of a stream SHALL NOT be limited. The limit is a constant, not a setting.

#### Scenario: A stalled stream is ended
- **WHEN** the upstream sends one delta, or none, and then nothing for the idle limit
- **THEN** the stream ends with `deadline_exceeded` and the upstream call is cancelled
- **VERIFIED BY**: `edge/gateway/internal/edge/stream_idle_test.go` `TestStalledStreamEndsWithDeadlineExceeded`

#### Scenario: A steady stream longer than the limit completes
- **WHEN** the upstream keeps sending deltas at intervals under the idle limit for longer than the limit in total
- **THEN** every delta is delivered and the stream ends without an error
- **VERIFIED BY**: `edge/gateway/internal/edge/stream_idle_test.go` `TestSteadyStreamLongerThanTheIdleLimitCompletes`

#### Scenario: A slow reader is not cut
- **WHEN** each write to the client takes longer than the idle limit while the upstream answers at once
- **THEN** every delta is delivered and the upstream call is not cancelled
- **VERIFIED BY**: `edge/gateway/internal/edge/stream_idle_test.go` `TestSlowReaderIsNotCutByTheIdleLimit`

### Requirement: A stored chat message reaches the open live room of its thread as a hint

For each `platform.chat.v1.ChatMessage` event on `CHAT_EVENTS_TOPIC`, every `gateway` replica SHALL send one `chat.message`
event to its own open connections of the room `chat:<thread id>`. The data of the event SHALL hold `message_id` and nothing
else: no text, no sender and no recipient. Other event types SHALL be ignored. A record that cannot be decoded, or that has no
thread id or message id, SHALL be skipped and counted, SHALL be logged with its partition and offset only, and SHALL NOT stop
the feed.

#### Scenario: A participant with an open room gets the hint
- **WHEN** a participant holds the live room of a thread open and a message event of that thread is published
- **THEN** the connection receives one `chat.message` event whose data is exactly the message id
- **VERIFIED BY**: `edge/gateway/internal/app/chat_feed_test.go` `TestChatEventReachesTheOpenRoom`

#### Scenario: The hint holds the message id only
- **WHEN** the event that `chat` publishes for a message is applied
- **THEN** the room of its thread gets the data `{"message_id": "<id>"}` and no other key
- **VERIFIED BY**: `edge/gateway/internal/chatfeed/feed_test.go` `TestHintHoldsOnlyTheMessageID`

#### Scenario: Every replica delivers the message
- **WHEN** two gateway replicas read the same topic and one message event is published
- **THEN** the rooms of both replicas get the hint
- **VERIFIED BY**: `edge/gateway/internal/chatfeed/feed_test.go` `TestEveryReplicaDeliversTheMessage`

#### Scenario: A bad record is skipped and counted
- **WHEN** an undecodable record with a user id as its key is published, and then a message event
- **THEN** the message event is delivered, one record is counted as skipped, and one warn line holds the partition and the offset but not the key
- **VERIFIED BY**: `edge/gateway/internal/chatfeed/feed_test.go` `TestUndecodableRecordIsSkippedAndCounted`

#### Scenario: An event without ids is not broadcast
- **WHEN** an event of another type, a message without a thread id and a message without an id are applied
- **THEN** no room gets an event, and only the two messages are refused as bad records
- **VERIFIED BY**: `edge/gateway/internal/chatfeed/feed_test.go` `TestOtherTypesAndMissingIDsAreNotBroadcast`
