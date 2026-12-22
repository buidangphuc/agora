## Why

The 2026-12-18 review of `team-gateway` was verified against the code (W1 to W3 of the verification report) and confirmed these edge defects:

- Anonymous Connect callers are rate limited by the socket peer. `limitKey` (`internal/edge/interceptors.go`) returns `"ip:" + clientIP(peer)`, while the plain-HTTP routes already use the trusted-proxy client IP. With `TRUSTED_PROXIES` naming the three frontends, all anonymous server-rendered traffic shares one bucket (20 rps, burst 40). The frontends forward `X-Forwarded-For` only on session calls, so even a gateway fix would leave other anonymous calls on the frontend's address.
- Only `ChatService` has a read cap (`server.go`); every other handler accepts any message size (connect-go default is unlimited), so a public unary RPC buffers an arbitrary body before the upstream's 4 MiB gRPC limit refuses it. The HTTP server sets only `ReadHeaderTimeout`, so idle keep-alive connections never time out.
- `/api/events/live` is registered without `edgeHTTP`: no rate limit, no request id, no `edge.request` line; each anonymous connection to a new `listing:<x>` room adds a map entry, a goroutine and a channel.
- `internal/token/jwks.go` refreshes inline on every request once the cache is older than the TTL: no single flight, and a failed fetch leaves `lastFetch` unset, so every request stalls up to 5 s until a fetch succeeds.
- The revocation consumer marks a partition pending when its end offset is above 0, but a partition whose records all aged out never delivers a record, so the `revocation` check stays NOT_SERVING for good. The lag gauge changes only when a fetch returns records, so a stalled consumer keeps reporting its last value.
- The collector copies `currency`, `coupon`, `itemCategory`, `itemListId`, `itemListName`, `shippingTier` and `paymentType` into the event without a length cap or scrubbing, so up to 64 KiB of free text including emails reaches `analytics.events`.

initiative: review-fixes-2026-12-18 (no `plans/` folder; decisions in the coordinator scratchpad)

Decision by the user (2026-12-18, not reopened here): D3. The anonymous rate limit uses the trusted-proxy client IP on every path, and all three frontends forward the client IP on every gateway call.

## What Changes

- `limitKey` takes the client IP from the client context the edge already stamps in `admit` (falling back to the socket peer), for unary calls and streams.
- `team-frontend`, `team-frontend-seller`, `team-frontend-admin`: the shared gateway interceptor (`src/lib/gateway/auth.ts`, byte-identical in the three apps) sends `X-Forwarded-For` derived from the inbound request by `clientContextFrom` on every call, ambient through `next/headers` with an explicit client context taking precedence. `User-Agent` stays on session calls only.
- Default `connect.WithReadMaxBytes(4 MiB)` on every service handler (chat keeps 16384); `http.Server.IdleTimeout` 120 s; both are constants.
- `/api/events/live` wrapped in `edgeHTTP` with the shared limiter.
- JWKS: single-flight refresh, background refresh for a stale cache with a cached `kid`, 10 s failure backoff, stale keys served meanwhile.
- Revocation consumer: capture start and end offsets; a partition is pending only if `end > start`; lag gauge recomputed every 5 s from polled end offsets.
- Collector: truncate then scrub the seven remaining free-text fields.
- Spec deltas: `edge-stream-and-http-policy` (ADDED three requirements), `gateway-service-runtime` (MODIFIED revocation consumer and JWKS requirements), `edge-tracking-collector` (ADDED), `frontend-session-client-context` (MODIFIED one requirement, ADDED one).

## Defaults chosen

Each follows an existing convention; flip at review.

| Fork | Choice | Why |
|---|---|---|
| Read cap value and scope | one 4 MiB constant for every non-chat service, chat keeps `STREAM_MAX_REQUEST_BYTES` | matches the upstream gRPC receive limit; no per-service numbers to maintain |
| Cap and idle timeout as env keys | hardcoded constants, no new key | `gateway-service-runtime` requires `.env.example` to list exactly the declared keys; a new key needs its own delta |
| `IdleTimeout` value | 120 s | above typical browser keep-alive (60 s), below load-balancer idle timeouts; matches nothing existing, easy to change |
| Server `ReadTimeout` / `WriteTimeout` | none | a server-wide write timeout would cut `StreamChat` and `/api/events/live` |
| SSE logging | the `edgeHTTP` line is written at disconnect, no open-time line | what `edgeHTTP` does for every route today |
| SSE concurrent-connection cap | none; the open-rate limit bounds growth | a cap is new behaviour and a new setting |
| JWKS refresh shape | lazy single-flight (no ticker); stale cache with a known `kid` serves at once and refreshes in the background; unknown `kid` or first fetch waits for the one shared fetch (5 s bound) | keeps "first fetch is lazy" and the existing 10 s unknown-`kid` floor |
| JWKS failure backoff | 10 s | reuses the existing unknown-`kid` floor constant |
| Revocation readiness | start and end offsets (`end > start` is pending) | the smallest fix named in the report; the position-based variant is not needed for aged-out partitions |
| Lag gauge | end offset polled every 5 s in the existing probe loop, minus next offset to apply (start offset when nothing applied) | no new goroutine |
| Collector truncation | truncate (not drop) then `scrubText`; `currency` 8 runes, the other six 128 runes | the report's default; 128 is the existing id cap |
| Client IP on every frontend call | IP only; browser `User-Agent` stays on session calls | the gateway needs the IP for the bucket; UA is not needed elsewhere and the existing session-client-context requirement scopes it |
| How the frontends attach the IP | in the shared interceptor from the ambient request (`headers()`), explicit context wins, none outside a request | covers the 22 `makeClients` call-sites and `sessions.ts`, `refresh.ts`, `revoke.ts` without touching each |

## Non-goals and out of scope

- Out of scope (report side finding): SSE `chat:*` rooms admit any authenticated principal, not only thread participants (`authorizeRoom` has no `chat` case).
- No account of `Broadcast` having no caller; no per-IP SSE connection cap; no background JWKS ticker.
- Other collector fields (ids, property keys) are not scrubbed in this change.
- No proto change and no change to `team-gateway/.env.example`.

## Impact

- Repos: `team-gateway` (edge, app, token, revocation, tests, FEATURES.yaml), and `src/lib/gateway/` of `team-frontend`, `team-frontend-seller`, `team-frontend-admin`.
- Existing tests that change: `TestRefreshSessionAnonymousRateLimited` keeps its meaning (direct caller); `internal/edge/session_client_context` style tests of the three frontends (`sessions.test.ts` assertion that `ListSessions` carries neither header) change to "IP only".
- Deploy order: gateway first (it still honours the peer when no `X-Forwarded-For` arrives), then the frontends.
- Behaviour change to watch: after deploy, anonymous SSR traffic is spread over real client buckets; a shared NAT address becomes one bucket (as for any direct caller).

## Non-functional requirements

- Latency: the rate-limit key lookup is a context read; token verification never waits for a fetch when the `kid` is cached; no p95 regression above 1 ms.
- Availability: a slow or down identity no longer stalls bearer requests; readiness no longer sticks on aged-out partitions.
- Limits: request cap 4 MiB (chat 16384); `IdleTimeout` 120 s; JWKS failure backoff 10 s; collector caps 8 and 128 runes.

## Data classification

| Field | Class | Purpose | Basis | Retention |
|---|---|---|---|---|
| Client IP in `X-Forwarded-For` (frontend to gateway) | Personal (network identifier) | Per-client rate limiting and the existing audit context | Legitimate interest (abuse protection, security) | Held in memory as a limiter key until the idle bucket is evicted; never logged raw (the existing `edge.request` rules apply); no new storage |
| `coupon`, `itemCategory`, `itemListId`, `itemListName`, `shippingTier`, `paymentType` in beacons | Possibly personal if a client puts it there | Analytics of commerce events | Existing tracking consent basis, unchanged | Existing `analytics.events` retention; now truncated and scrubbed before publish |

## Threat model

- Assets: gateway memory and goroutines, per-client fairness, readiness correctness, analytics data cleanliness.
- Abuse cases: one anonymous client exhausting the shared SSR bucket for everyone; oversized bodies; unbounded SSE opens; JWKS fetch storms against identity; spoofed `X-Forwarded-For` (honoured only from `TRUSTED_PROXIES`, and the frontend takes the `TRUSTED_PROXY_HOPS`-from-right entry, never the leftmost); personal data smuggled into free-text beacon fields.
- Authz rule: unchanged; the client IP is used only as a rate-limit key and audit context, never for authorization.
