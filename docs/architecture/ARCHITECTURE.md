# Architecture

The platform is one repository of independently built units ([`units.yaml`](../../units.yaml)); each service has its own
directory, database and image. Services talk over **gRPC**, defined once in `contracts`. The services form ten
bounded contexts: [CONTEXT_MAP.md](CONTEXT_MAP.md), ADR-0020.

```
browser ─▶ apps/{buyer,seller,admin,shipping} ──┐
           (Next.js SSR)                        ├─▶ gateway (Go) ─gRPC─▶ services
native app (not built) ─────────────────────────┘      (edge)            (Go, ai in Python)
```

## The 3 rules (do not break)

**Rule 1 — Frontend/BFF only talks to the Gateway.**
The Next.js/BFF layer calls **only** `gateway`, never a service directly.
It holds no business logic — shaping for the UI, nothing more.

**Rule 2 — Gateway routes and orchestrates; it holds no business logic.**
The Gateway knows *who to call* and *timeouts*, not *what the answer is*. Its
outward JSON (Connect, for a later native app) stays a **generic** 1:1 reflection of gRPC —
the moment a client needs tailored aggregation, that logic goes in a BFF, never
in the Gateway.

**Rule 3 — Each service owns its DB schema.**
No service holds another service's DB connection string. Want another service's
data? Call its gRPC — **never** join across DBs.

## Protocol per hop

| Hop | Protocol |
|---|---|
| Browser (web/wap) → Next.js | HTTP/SSR |
| Browser → Gateway (tracking) | HTTP JSON (`POST /api/track`) |
| Next.js (server-side) → Gateway | Connect |
| Native app → Gateway (not built) | JSON (generic, Connect) |
| Gateway → service | gRPC |
| Service ↔ service (sync) | gRPC |
| Service → service (async event) | Kafka event (`<domain>.events`) |

Browsers cannot speak raw gRPC — the Gateway edge adapts (Connect, gRPC-web and gRPC on
one port, plus SSE on `/api/events/live`, which no app uses yet). Everything east-west that is synchronous is gRPC.

## Async, events, and read-models

Not everything is a synchronous gRPC call. Kafka is the only broker (ADR-0002):

- **Kafka = event streaming.** A service publishes state-change events to
  `<domain>.events` (key = aggregate id) wrapped in a `platform.events.v1.EventEnvelope`
  (carries `principal` + `traceparent`/`request_id`). Other services consume them.
- **No work queue.** Scheduled work is a batch job (compose profile, CronJob) or a ticker
  inside the owning service; retries and dead letters are handled by the event consumer.

This enables **CQRS read-models** (ADR-0005): a service owns the write-model
(source of truth in its DB) and emits events; a *different* service consumes them
to maintain a derived, rebuildable read-model. First instance: `listing` writes
listings → `search` indexes them into OpenSearch for buyer search. A read-model
is rebuilt by replaying its topic, so it holds nothing the events don't carry.

## Consistency hardening at the purchase seam

The purchase path is made durable so state cannot silently diverge across the
order/listing/payment seam:

- **Durable saga + compensation** (`docs/adr/0007`): `order` persists reservation/saga
  state before external effects; compensations run on a fresh context and are
  retried/parked, never discarded.
- **Inventory reservation model** (`docs/adr/0008`): `ReserveStock` is idempotent on a
  caller-supplied `reservation_id` (retries never double-decrement), and reservations
  carry a TTL swept back to available stock if a checkout crashes. Units of a committed
  reservation can come back in parts (`ReturnStock`), once per key of the caller.
- **Payment↔order event integration** (`docs/adr/0009`): settle is event-carried —
  `payment` emits `platform.payment.v1.PaymentSettled` and `UndoMoneyChanged`, which `order` reads, and
  `PayoutChanged`, `SellerBalanceChanged` and `UnmatchedMoneyChanged`, which `notification` reads, on `payment.events` via its
  transactional outbox; `order` consumes `PaymentSettled` idempotently to reach PAID (no
  fire-and-forget RPC dual-write). Consumers commit offsets only after the handler
  succeeds, retrying then routing poison records to a dead-letter topic of the consumer
  (`payment.events.dlq` here; all of them in [DATA_ARCHITECTURE.md](DATA_ARCHITECTURE.md)); read-model docs
  carry a monotonic `version` guard.
- **Service zero-trust** (`docs/adr/0010`): the interim decision is a gitops NetworkPolicy that
  restricts each service's gRPC port to `gateway` (+ required intra-namespace peers). The chart
  renders it from `networkPolicy.allowFrom`, but `networkPolicy.enabled` is off in every environment
  file and only `ai` turns its own on. mTLS is not built, so a workload that reaches a service
  port can still forge a principal.

## Contract is the source of truth

`contracts` is the only place a message or RPC is defined. Generated code is
never hand-edited. Contract changes are **versioned** and consumed deliberately —
see `docs/adr/0021-one-proto-source.md`.

## Cross-cutting standards

- **Auth** (`docs/adr/0003`): a resolved `platform.common.v1.Principal` (`id`, `type`,
  `scopes`) flows on every call; interceptors resolve it from gRPC metadata.
  Scope checks gate RPCs. The JWT is RS256, verified only by the gateway (`docs/adr/0006`); each web
  app keeps it in its own httpOnly cookie. See [SECURITY_AND_RELIABILITY.md](SECURITY_AND_RELIABILITY.md).
- **Observability** (`docs/adr/0004`): OpenTelemetry. Interceptors propagate W3C
  `traceparent` + a bridged `x-request-id` on every hop. Exporter is swappable.
- **UI System Design & Frontend Architecture** (`UI_SYSTEM_DESIGN.md`): W3C DTCG
  3-tier token hierarchy (Core → Semantic → Component), Next.js 15 App Router
  SSR-first principles, primitive component library, and zero layout-shift rules.
- **DB-per-service** (Rule 3), **fixed stack** (versions and pins: `AGENTS.md` §7).
