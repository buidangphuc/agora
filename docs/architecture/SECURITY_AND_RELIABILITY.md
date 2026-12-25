# Security and reliability

What protects the platform and what happens when a part of it fails, as the code does it now. Agora is not in production:
the last section says what a production setup would still need.

---

## 1. Authentication and authorization

```
browser ─▶ Next.js app (httpOnly session cookie)
                │  Authorization: Bearer <JWT>
                ▼
┌──────────────────────────── gateway (:8080) ────────────────────────────┐
│ 1. Verifies the RS256 signature once, with the public keys of identity  │
│    (JWKS), and checks that the session is not revoked                   │
│ 2. Turns the claims into a Principal { id, type, scopes }               │
│ 3. Checks the scope of the procedures in policy.go (admin and others)   │
│ 4. Builds new gRPC metadata; no client header is copied:                │
│      x-principal-id: "usr_abc"                                          │
│      x-principal-type: "user"                                           │
│      x-principal-scopes: "listing.read,listing.write"                   │
└────────────────────────────────────┬────────────────────────────────────┘
                                     │  gRPC, plaintext, with the metadata
                                     ▼
┌──────────────────────────────── services ───────────────────────────────┐
│ 1. An interceptor puts the forwarded principal in the context           │
│ 2. The handler calls RequireScopes("listing.write")                     │
│ 3. A missing scope is PermissionDenied (gRPC code 7), no principal is   │
│    Unauthenticated (code 16)                                            │
└─────────────────────────────────────────────────────────────────────────┘
```

- **A client cannot set its own rights.** The gateway writes the `x-principal-*` metadata itself on every call
  (`edge/gateway/internal/edge/forward.go`, `outgoingMD`).
- **An invalid token is an error.** A bearer token that does not verify gets Unauthenticated; it is not downgraded to an
  anonymous caller. A request without a token is anonymous with the scopes of `PUBLIC_SCOPES` (`listing.read,search:read`).
- **One signature check per request.** The services do not verify the JWT again.
- **Revocation.** `identity` publishes `SessionRevoked`; the gateway keeps the revoked session ids in memory and refuses
  their tokens. The gateway is not ready until it has read the topic.
- **Scopes** come from the role: `admin`, `labeler`, `seller`, `buyer` (`contexts/identity/identity/internal/authz/scopes.go`).
  Some scopes, such as `audit.write`, belong to service principals only.
- **Admin mutations** are audited first and fail closed (rule 6 in `AGENTS.md`).

### Limit of this model

This is not zero trust. Services accept the `x-principal-*` metadata of any caller that reaches their port, and the
connections between services have no TLS (`packages/go/pkg/upstream/upstream.go` uses insecure credentials). mTLS is not built.
[ADR-0010](../adr/0010-service-zero-trust.md) closes the gap at the network with a NetworkPolicy. The chart can render one for
each service from its `networkPolicy.allowFrom`, but the switch is off in every environment file; only `ai` turns its own
policy on (`infra/gitops/services/ai.yaml`), and the e2e preview turns that one off again (`infra/gitops/envs/e2e.yaml`). Some of the raw manifests (for example `modelserve`, `qdrant`, `mlflow`) carry
their own policy. The compose stack has none.

---

## 2. Rate limits, CORS and cookies

1. **Rate limit at the gateway.**
   - A token bucket (`golang.org/x/time/rate`) per user id, or per client IP for anonymous callers.
   - Default 20 requests per second with a burst of 40 (`RATE_LIMIT_RPS`, `RATE_LIMIT_BURST`). Compose sets 1000 and 2000.
   - `POST /api/track` has its own bucket: 5 per second, burst 20 (`TRACK_RATE_LIMIT_RPS`, `TRACK_RATE_LIMIT_BURST`).
   - `/api/payments/callback/{provider}` has its own bucket: 50 per second, burst 200 (`CALLBACK_RATE_LIMIT_RPS`, `CALLBACK_RATE_LIMIT_BURST`).
   - Over the limit, an RPC gets `resource_exhausted` (HTTP 429 over Connect) before any service is called. The plain HTTP
     routes answer 429 with `Retry-After: 1`.
   - The buckets live in the memory of one gateway process. With N gateways a caller gets N times the limit.
   - `X-Forwarded-For` counts only when the peer is in `TRUSTED_PROXIES`.
   - This limits one caller. It is not protection against a distributed attack.
2. **Rate limit in `ai`.** Per principal, 60 requests per 60 s, on HTTP and, over gRPC, on `ChatService.StreamChat` only, counted in Redis (`RATE_LIMIT_PRINCIPAL_PER_MINUTE`,
   `RATE_LIMIT_WINDOW_SECONDS`). On gRPC, if Redis fails the call passes.
3. **Login.** There is no limit or lockout for failed logins of its own; only the gateway limit applies.
4. **CORS.** The gateway allows the origins of `CORS_ORIGINS` (default `http://localhost:3000`; compose lists the three apps),
   with credentials.
5. **Cookies.** Each app keeps its token in its own `httpOnly` cookies (`packages/web/session/src/config.ts`):

   | App | Cookies | SameSite | Lifetime (access / refresh) |
   |---|---|---|---|
   | buyer | `session`, `agora_refresh` | Lax | 1 h / 30 days |
   | seller | `seller_session`, `seller_refresh` | Lax | 1 h / 30 days |
   | admin | `admin_session`, `admin_refresh` | Strict | 30 min / 8 h |

   The `Secure` flag is set when `COOKIE_SECURE=true` or when the request came over HTTPS (`X-Forwarded-Proto`). The seller and
   admin cookies then also get the `__Host-` prefix. `SameSite` is the protection against cross-site requests; there is no
   separate CSRF token.

---

## 3. Timeouts, retries and degradation

```
request ─▶ gateway ─▶ [ deadline 5 s per attempt ] ─▶ service ─▶ [ deadline 2 s ] ─▶ other service
              │
              ├─ a read that fails with UNAVAILABLE ─▶ up to 2 retries with jitter (50 to 200 ms)
              └─ a write or an AI call ─▶ never retried
```

1. **Deadlines.**
   - Gateway to service: `CALL_TIMEOUT_SECONDS` (5 s) per attempt; AI generation: `AI_CALL_TIMEOUT_SECONDS` (30 s).
   - Service to service: 2 s by default (`DefaultTimeout` in `packages/go/pkg/upstream`), never longer than what the
     incoming request has left, minus 500 ms. Some clients set their own value.
2. **Retries.** The gateway retries reads only: `RETRY_MAX` (2) retries, and only on `UNAVAILABLE`. `order` retries the release
   of a stock reservation and then leaves it to a sweep (ADR-0007). Kafka consumers: see
   [DATA_ARCHITECTURE.md](DATA_ARCHITECTURE.md), section 4.
3. **Circuit breaker.** Only the LLM calls of `ai` have one, per model, and only when `CHAT_FALLBACK_MODELS` names a second
   model (it is empty by default): after 3 transient failures in a row the model is
   skipped for 30 s and the next one answers (`LLM_BREAKER_FAILURE_THRESHOLD`, `LLM_BREAKER_COOLDOWN_SECONDS`). The Go package
   `packages/go/pkg/resilience` offers a breaker, but no service uses it.
4. **Degradation.**

   | What fails | What the user gets |
   |---|---|
   | `search` or OpenSearch | the search page shows an error with a retry link; the gateway does not fall back to `listing` or to a cache |
   | `modelserve` (embeddings) | search answers with words only, without the search by meaning |
   | `ai` tag classification | the listing is indexed with `tags_pending` and keeps the tags it had |
   | the ranking or candidates of a recommendation | the popular list; if `ai` is unavailable, the row is not shown |
   | Kafka | writes still succeed; events wait in the outbox tables |
   | `audit` | admin mutations are refused |
   | Flipt | `checkout-enabled` counts as on |

---

## 4. Backup and recovery

| Item | State |
|---|---|
| PostgreSQL backup | the CronJob `postgres-backup` (`infra/gitops/platform/backup`) runs `pg_dump` for each service database every day at 02:00 UTC, uploads to the MinIO bucket `postgres-backups` and deletes dumps older than 7 days. Up to 24 hours of data can be lost |
| Point-in-time recovery | not built: no WAL archiving and no streaming replica |
| Restore | not automated and no runbook describes it |
| Kafka | one broker, 1 replica per topic: losing its volume loses the events that were not consumed |
| OpenSearch | a read model. The indexer rebuilds it by reading `listing.events`, `order.events` and `engagement.events` from the start, as far as the topics still hold the events |
| Whole cluster | ArgoCD applies `infra/gitops` again. The cluster is a local kind cluster (`infra/cluster`); there is no Terraform |
| Local stack | no backup |

No recovery time or recovery point target is set or measured.

---

## 5. What production would still need

- Service identity (mTLS), or at least the NetworkPolicy switched on.
- A rate limit shared by all gateways, and protection against distributed attacks in front of them.
- A limit on failed logins.
- WAL archiving, a tested restore, and more than one replica of PostgreSQL, Kafka and OpenSearch.
