## ADDED Requirements

### Requirement: Anonymous callers are limited by the trusted-proxy client IP on every path

For every Connect unary call, Connect stream and plain-HTTP route that charges the per-identity bucket, `team-gateway` SHALL key the bucket of an anonymous caller by the client IP the edge resolved for the request (the `X-Forwarded-For` entry honoured only when the socket peer is listed in `TRUSTED_PROXIES`, otherwise the socket peer address), never by the raw socket peer. An authenticated caller SHALL keep a bucket keyed by user id whatever the IP. The IP SHALL be taken from the same client context the edge stamps on the call and logs, so the limiter, the `edge.request` line and the forwarded audit context agree.

#### Scenario: Anonymous callers behind one trusted proxy get separate buckets
- **WHEN** the socket peer is a `TRUSTED_PROXIES` address and anonymous client A (`X-Forwarded-For: 203.0.113.9`) sends 41 unary calls at once against `RATE_LIMIT_BURST` 40, then anonymous client B (`X-Forwarded-For: 203.0.113.10`) sends one call
- **THEN** A's calls 1 to 40 are forwarded, A's call 41 is answered `resource_exhausted`, and B's call is forwarded
- **VERIFIED BY**: team-gateway `internal/edge` `TestAnonymousUnaryLimitKeyedByForwardedClientIP`

#### Scenario: An anonymous stream is limited by the forwarded client IP
- **WHEN** the socket peer is a trusted proxy and anonymous client A opens more `StreamChat`-style streams at once than the burst, then client B opens one
- **THEN** at least one of A's streams ends with `resource_exhausted` and B's stream is served
- **VERIFIED BY**: team-gateway `internal/edge` `TestAnonymousStreamLimitKeyedByForwardedClientIP`

#### Scenario: A forwarded address from an untrusted peer is ignored (permission)
- **WHEN** a peer that is not in `TRUSTED_PROXIES` sends anonymous calls with a different `X-Forwarded-For` value on each call
- **THEN** every call is charged to the one bucket of the peer's own address and the 41st call is answered `resource_exhausted`
- **VERIFIED BY**: team-gateway `internal/edge` `TestAnonymousLimitIgnoresForwardedForFromUntrustedPeer`

#### Scenario: A trusted proxy that forwards no client IP falls back to its own address (boundary)
- **WHEN** a trusted peer sends anonymous calls with no `X-Forwarded-For`
- **THEN** the calls are charged to the bucket of the peer address, as before
- **VERIFIED BY**: team-gateway `internal/edge` `TestAnonymousLimitFallsBackToPeerWithoutForwardedFor`

#### Scenario: An authenticated caller is limited by user id, not by IP
- **WHEN** one signed-in user sends calls from two different forwarded client IPs and a second user sends from the first user's IP
- **THEN** the first user's calls share one bucket across both IPs and the second user's bucket is untouched
- **VERIFIED BY**: team-gateway `internal/edge` `TestAuthenticatedLimitKeyedByUserNotIP`

#### Scenario: The existing anonymous bucket behaviour is unchanged for direct callers
- **WHEN** one anonymous client IP sends 41 `RefreshSession` calls at once with no proxy in front
- **THEN** calls 1 to 40 are forwarded and call 41 is answered `resource_exhausted`
- **VERIFIED BY**: team-gateway `internal/edge` `TestRefreshSessionAnonymousRateLimited`

### Requirement: Every service has a request size cap and the server closes idle connections

`team-gateway` SHALL refuse a request message larger than 4 MiB (4 194 304 bytes) to any non-chat service with the Connect error code `resource_exhausted` before any upstream call, matching the upstream gRPC receive limit; `ChatService` SHALL keep its `STREAM_MAX_REQUEST_BYTES` cap (default 16384). The HTTP server SHALL set `IdleTimeout` to 120 seconds, SHALL keep `ReadHeaderTimeout` at 10 seconds, and SHALL NOT set a server-wide `ReadTimeout` or `WriteTimeout`, because either would cut `StreamChat` and `/api/events/live`. Both values are constants: no new environment key is declared and `.env.example` still lists exactly the declared keys.

#### Scenario: An oversized request to a public unary RPC is refused
- **WHEN** an anonymous caller posts a 4 MiB + 1 byte message to a public unary RPC such as `SearchService/Search`
- **THEN** the call fails with `resource_exhausted` and the upstream receives no call
- **VERIFIED BY**: team-gateway `internal/edge` `TestOversizedUnaryRequestRefusedBeforeUpstream`

#### Scenario: A request at the cap is forwarded (boundary)
- **WHEN** a caller posts a message of exactly 4 194 304 bytes to a unary RPC
- **THEN** the gateway forwards it to the upstream
- **VERIFIED BY**: team-gateway `internal/edge` `TestUnaryRequestAtCapIsForwarded`

#### Scenario: Chat keeps its smaller cap
- **WHEN** a logged-in buyer calls a `ChatService` procedure with a 20 000-byte message and another service with a 20 000-byte message
- **THEN** the chat call fails with `resource_exhausted` and the other call is forwarded
- **VERIFIED BY**: team-gateway `internal/edge` `TestChatKeepsStreamMaxBytesWhileOthersGetDefaultCap`

#### Scenario: Every registered handler has a read cap
- **WHEN** the edge registers its Connect handlers
- **THEN** each registered service path refuses a message over its cap, and no handler allows an unbounded size
- **VERIFIED BY**: team-gateway `internal/edge` `TestEveryServiceHandlerHasReadCap`

#### Scenario: The server times out idle connections but never a stream
- **WHEN** the HTTP server is constructed
- **THEN** `IdleTimeout` is 120 s, `ReadHeaderTimeout` is 10 s, `ReadTimeout` and `WriteTimeout` are 0, and a stream that stays open longer than `IdleTimeout` is not closed by it
- **VERIFIED BY**: team-gateway `internal/app` `TestServerTimeoutsAreIdleOnlyAndNeverCutStreams`

#### Scenario: Settings still list exactly the declared keys
- **WHEN** the declared env keys are compared with `.env.example`
- **THEN** they are the same set and neither the cap nor the idle timeout appears as a key
- **VERIFIED BY**: team-gateway `internal/config` `TestEnvExampleInSync`

### Requirement: The live events route gets the plain-HTTP edge policy

`GET /api/events/live` SHALL be wrapped like the other plain-HTTP routes: it SHALL charge the caller's per-identity bucket on open (anonymous callers by the trusted-proxy client IP) and answer HTTP 429 without subscribing when the bucket is empty, SHALL validate or mint and echo `X-Request-Id`, and SHALL write one `edge.request` log line per connection when it ends, carrying the route, principal, final status, duration and request id. The wrap SHALL keep response flushing working so events stream as before, and the credential, room and expiry rules of the SSE requirement are unchanged. A per-connection concurrent cap is not part of this requirement.

#### Scenario: A flood of anonymous opens is throttled
- **WHEN** one anonymous client IP opens 60 `/api/events/live?room=global` connections back to back against `RATE_LIMIT_BURST` 40
- **THEN** the first 40 are served and the later ones are answered HTTP 429, and the broker holds no subscription for the refused ones
- **VERIFIED BY**: team-gateway `internal/edge` `TestSSEOpenIsRateLimitedPerClientIP`

#### Scenario: A refused open leaves no room behind
- **WHEN** an anonymous client whose bucket is empty requests `room=listing:never-seen-before`
- **THEN** the answer is HTTP 429 and the broker has no entry for that room
- **VERIFIED BY**: team-gateway `internal/edge` `TestSSERefusedOpenCreatesNoRoom`

#### Scenario: A connection logs one edge.request line and echoes the request id
- **WHEN** a client opens `/api/events/live?room=global` with `X-Request-Id` "sse-req-1" and then closes it
- **THEN** the response carries `X-Request-Id` "sse-req-1" and exactly one `edge.request` line with that id is written after the close
- **VERIFIED BY**: team-gateway `internal/edge` `TestSSEWritesOneEdgeRequestLineAtClose`

#### Scenario: Events still stream through the wrapper
- **WHEN** a client holds an open public-room connection and the broker publishes an event to the room
- **THEN** the client receives the event without waiting for the connection to close
- **VERIFIED BY**: team-gateway `internal/edge` `TestSSEStillFlushesThroughEdgeWrapper`

#### Scenario: Credential rules are unchanged (permission)
- **WHEN** an anonymous client requests `room=user:<other id>` and a signed-in user requests another user's room
- **THEN** both are refused exactly as before, and a public room stays open past token expiry
- **VERIFIED BY**: team-gateway `internal/edge` `TestSSEPublicRoomsAndRoomAuthorizationUnchanged`
