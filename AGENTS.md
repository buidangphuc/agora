# AGENTS.md — Marketplace

Portable working guide for any coding agent (Antigravity, Claude Code, Cursor,
Codex, …) opening this workspace. It is the **map**: where code lives, the rules
you must not break, and the recipe for adding features. Read this first.

> Single source of truth for architecture is `platform-core/docs/` +
> `platform-core/docs/ADR/`. This file summarizes and points there — when a rule
> changes, edit the doc/ADR, not just this file.

---

## 1. What this is

An **AI-first marketplace** (Shopee-like) in **one git repository** of
independently built units, one directory each: `platform-core` holds the
contract + infra + rules; each `team-*` directory, and each `contexts/<context>/<unit>` of the
root Go module (ADR-0023), holds exactly one service or web app. "Repo" below means such a directory. The units form **ten bounded contexts**: read
[`platform-core/docs/CONTEXT_MAP.md`](platform-core/docs/CONTEXT_MAP.md) before adding
a unit or a call between units. Services talk **gRPC**, defined once in
`platform-core/packages/proto`. Browsers reach services only through one edge
(`team-gateway`). Write-side emits **Kafka** events; a separate read-side service
consumes them (CQRS).

```
browser ─▶ team-frontend{,-seller,-admin} (Next.js SSR) ─▶ team-gateway (Connect edge) ─gRPC─▶ services
                                                                          │
   team-domain ──(Kafka: listing.events)──▶ team-search (OpenSearch read-model)
```

## 2. The units (all exist and run)

| Repo | Lang | Role | gRPC port |
|---|---|---|---|
| **platform-core** | — | Contract (proto), infra (compose), ADRs, tooling, seed | — |
| **platform-e2e** | Python | pytest-bdd + Playwright E2E platform (POM, per-scenario World, tag-driven API seeding); drives team-frontend :3000, team-frontend-seller :3001 and team-frontend-admin :3002 via the gateway :8080 | — |
| **team-identity** | Go | Register/login, issues RS256 JWT + serves JWKS (:50063), role→scopes, password reset | :50053 |
| **team-domain** | Go | Listing write-model + owner enforcement, emits Kafka events | :50051 |
| **team-search** | Go | Consumes `listing.events` → OpenSearch; search/suggest (read-model) | :50052 |
| **team-engagement** | Go | Favorites, stats, reviews, Q&A, disputes | :50054 |
| **order** | Go | Distributed Saga purchase, cart, SPX shipment & RMA returns | :50055 |
| **team-payment** | Go | Mock payment transactions, refund & seller wallet payouts | :50056 |
| **team-chat** | Go | Buyer-seller chat threads & real-time messaging | :50057 |
| **team-notification**| Go | In-app notification center | :50058 |
| **team-gateway** | Go | Connect edge: verify JWT once, rate-limit/CORS, forward to services | :8080 (HTTP) |
| **team-frontend** | TS | Next.js 15 App Router SSR; buyer app: consumer home, shopping, account + auth; `session`/`agora_refresh` cookies; no `/seller` or `/admin` route and no link to admin; "Kênh Người Bán" opens the seller app at `/login?next=/seller` | :3000 |
| **team-frontend-seller** | TS | Next.js 15 seller app: `/seller` centre, `/sell`, seller login (`?next=`) with its own `seller_session`/`seller_refresh` session, "Không có quyền" at `/forbidden`, logout clears only `seller_*` (ADR-0006) | :3001 |
| **team-frontend-admin** | TS | Next.js 15 admin app on its own host (ADR-0006): moderation, cases, users, audit, cockpit, platform vouchers, flash-sale campaigns, seller plans (read only); login (`?next=`) without registration, `admin_session`/`admin_refresh` (sameSite strict, short TTL), "Không có quyền" without scope `admin`, logout clears only `admin_*`, noindex; neither the buyer nor the seller app routes or links to it | :3002 |
| **fe-platform** | TS | AI-ready frontend platform (config, tokens, ui, contract, gateway-server, session, analytics, checks, Next.js app template). Member, with the three apps, of the one npm workspace at the repo root (`fe-platform/docs/ADR/0009-one-npm-workspace.md`) | — |
| **team-ai** | Python | FastAPI + gRPC AI service (AIService, ChatService, RecommendationService, SearchListings; :50060 gRPC) | :8000 |
| **team-analytics** | Go | Consumes `analytics.events`, `order.events`, `listing.events` and `engagement.events` into the analytics warehouse (DuckDB) and serves the read-only `AnalyticsQueryService` (seller funnel, revenue, forecast, admin reports); `ga4-relay` worker sends purchases to GA4 | :50059 |
| **team-promotion** | Go | Shop/platform vouchers + flash-sale campaigns; checkout redemption (reserve→commit/release); emits `promotion.events` | :50061 |
| **team-referral** | Go | Referral codes, invite tracking and rewards; short share links (`SharingService`, ADR-0022) (owns its DB) | :50062 |
| **team-verification** | Go | Seller/user KYC verification submissions (owns its DB) | :50064 |
| **audit** | Go | Audit event log (owns its DB) | :50066 |
| **team-eval** | Go | LLM eval labeling: Langfuse trace snapshots, blind labeling batches, labeler reliability, judge agreement and write-back, review items, buyer feedback, L1 run history; `eval_dash` read views for dashboards (owns `eval_db`) | :50067 (metrics HTTP 9467) |
| **platform-recsys** | Python | Offline ALS recommendation model trainer + candidate indexing (owns DB/Qdrant collection) | — |
| **platform-modelserve** | Python | Internal ML model serving router + Hugging Face TEI / vLLM runtime integration (ADR-0011) | :8100 (router HTTP) |
| **platform-finetune** | Python | LLM fine-tune pipeline imported from MLOps (Qwen2.5-0.5B on AG News); weekly gated training job publishing `finetune-classifier` to the shared registry; no consumer yet | — |
| **platform-featurestore** | Python | Batch job (`python -m featurestore materialize`) that turns warehouse Parquet exports into an offline snapshot and Redis online features; not a server (no port, proto, events or DB) | — |
| **platform-langfuse** | Python | Langfuse bootstrap and experiment CLI (`python -m langfuse_setup bootstrap`, `experiment`), LLM-judge evaluator prompts and the `chat-mock` dataset; the Langfuse stack itself is the compose profile `langfuse` in `platform-core/infra` (ADR-0019) | host :3030 (Langfuse UI) |
| **platform-forecast** | Python | Nightly batch job (`python -m forecast run`) that reads the `order_facts.parquet` export and writes p10/p50/p90 per listing to Redis DB 3 (`fc:v1:*`); not a server (no port, proto, events or DB) | — |

Shared Go packages (not a service): **`packages/go`** — config, logging, auth, Kafka, Postgres and gRPC wiring of every Go
service, plus the generated contract in `packages/go/gen` (gitignored). They are source of the one root Go module (`go.mod`,
ADR-0023), like every unit under `contexts/`. A `team-*` Go service that has not moved keeps its own `go.mod` and requires the
last released SDK, `v1.2.0`.

Shared library (not a service): **`platform-core/packages/py-modelregistry`** (package
`modelregistry`) — the MLflow registry client + publish gate that every trainer runs in-process
(ADR-0017). See §5b.

## 3. The rules you must not break

1. **Frontend/BFF talks only to the Gateway.** Never call a service directly. The
   frontend holds no business logic — UI shaping only.
2. **Gateway routes + orchestrates; holds no business logic.** It knows *who to
   call* and *deadlines*, not *what the answer is*. It verifies auth **once** and
   forwards a resolved principal downstream. Allowed edge policy is coarse and
   per-procedure only: not routing internal RPCs (501), a required scope such as
   `admin` (`edge/gateway/internal/edge/policy.go`), header validation and error
   sanitising. Ownership and resource-level checks stay in the owning service,
   which remains authoritative even where the edge also gates.
3. **Each service owns its DB.** No service holds another's DB connection string.
   Need another service's data? Call its gRPC — never join across DBs. A new
   synchronous call between units is declared in `units.yaml`
   (ADR-0020); `scripts/repo_doctor.py` fails on an undeclared one.
4. **Contract is source of truth.** A message/RPC is defined only in
   `platform-core/packages/proto`. Never hand-edit generated code. A proto change
   is a versioned PR to platform-core that affects everyone — don't fork the
   contract to suit one service.
5. **Kafka is the only broker** (ADR-0002): state-change **events** → Kafka topic
   `<domain>.events` (key = aggregate id), wrapped in
   `platform.events.v1.EventEnvelope`. Scheduled work is a batch job
   or a ticker in the owning service, not a queue message.
6. **Admin mutations audit first, fail closed.** Every call by a caller holding
   the `admin` scope (order: `order.admin`; team-promotion:
   `promotion.admin`) to a catalogued admin mutation
   RPC writes an `audit` event first (`AuditService.WriteAuditEvent`, action
   `<entity>.<verb>`, catalogue in `audit.proto`), including an admin who owns
   the resource. The write goes via the service's own service principal holding
   `audit.write` (never the caller's principal). If the audit write fails, the
   RPC returns `Unavailable` and makes no change. A caller without the admin
   scope (e.g. a seller acting on their own order) is never audited.

## 4. How the pieces wire

- **Auth (ADR-0003 + ADR-0006).** `team-identity` signs an **RS256** JWT (roles:
  admin/seller/buyer → scopes) with a private key it alone holds, and publishes
  its public key(s) at `GET /.well-known/jwks.json` (:50063). `team-gateway` is
  the **only** JWT verifier: it fetches + caches identity's JWKS and verifies the
  bearer by `kid` (holding **no** signing secret), resolves a
  `Principal{id,type,scopes}`, and forwards it to services as trusted
  `x-principal-{id,type,scopes}` gRPC metadata, plus `x-principal-sid` from the
  token's `sid` (rebuilt each hop, so a client cannot spoof it). Anonymous → public scopes. Services trust the forwarded
  principal and gate RPCs with scope checks (`RequireScopes`). Identity reads
  `JWT_PRIVATE_KEY`+`JWT_KID` (Vault, identity-only); the gateway reads only
  `JWKS_URL`. There is no shared `JWT_SECRET`.
- **CQRS (ADR-0005).** `team-domain` is the write-model (source of truth). On
  create/update/delete it publishes a `ListingChanged` event to Kafka
  `listing.events`. `team-search` consumes and upserts/deletes into OpenSearch —
  a rebuildable read-model (replay the topic to rebuild; it holds nothing the
  events don't carry). Search is hybrid by default:
  lexical plus semantic (k-NN on embeddings from modelserve), fused by RRF; see `contexts/catalog/search/README.md`.
- **Proto distribution (ADR-0021).** `.proto` files live only in `platform-core/packages/proto`.
  The Go units of the root module share `packages/go/gen`, generated by `packages/go/buf.gen.yaml` for the whole contract.
  Every other consumer's `buf.gen.yaml` reads them there, lists the packages it uses under `paths`, and
  runs `buf generate` **in its own tree** (`team-ai`: `scripts/gen_proto.py`; the three apps share `fe-platform/packages/contract`). Generated code is gitignored.
  platform-core never writes into another unit. `scripts/repo_doctor.py` fails on a second copy.

## 5. Local run

Go tests and `buf` run on the host (commands in `docs/agents/project.md`).
Infra + services run on the compose network `platform-core_default` (compose
project name `platform-core`).

```bash
# 0. everything at once, from the repo root (docker-compose.services.yaml does not work on its own)
docker compose up -d --build
#    traces, metrics and the Kafka UI are off by default:
docker compose --profile observability up -d

# 1. infra only (from platform-core/infra)
docker compose -p platform-core up -d      # postgres redis qdrant redpanda opensearch

# 2. each Go service: build + run its container on the platform-core_default network
#    (from the repo root: docker compose up -d --build team-<name>)

# 3. frontend
cd team-frontend && npm run dev             # http://localhost:3000
cd team-frontend-seller && npm run dev      # http://localhost:3001
cd team-frontend-admin && npm run dev       # http://localhost:3002 (admin)

# 4. seed demo data through the gateway
platform-core/tools/seed-marketplace.sh
```

Ports: gateway `:8080`, buyer app `:3000`, seller app `:3001`, admin app `:3002`, domain `:50051`, search `:50052`,
identity `:50053`, engagement `:50054`, promotion `:50061`, referral `:50062`, verification `:50064`, audit `:50066`. Modelserve router: `:8100`. Infra: redis `6379`, qdrant `6333/6334`, redpanda `19092` (host),
opensearch `9200`, otel-collector `4317` and Grafana `3003` (compose profile `observability`, off by default), MLflow `5050` (backed by `postgres-mlflow`, which has
no host port — reach it only from the compose network), Langfuse `3030` (compose profile `langfuse`, off by default).

Gateway env (must match reality): `HTTP_PORT`, `UPSTREAM_{AI,ANALYTICS,AUDIT,CHAT,EVAL,
ENGAGEMENT,IDENTITY,LISTING,NOTIFICATION,ORDER,PAYMENT,PROMOTION,RECOMMENDATION,REFERRAL,
SEARCH,VERIFICATION}_ADDR`, `JWKS_URL`, `RATE_LIMIT_RPS/BURST`, `CORS_ORIGINS`,
`OTEL_EXPORTER_OTLP_ENDPOINT`. (No shared `JWT_SECRET` — ADR-0006 made the gateway
a verify-only party that holds no signing material; it fetches identity's JWKS.)

## 5b. Training & model registry (ADR-0017)

- **Trainers** (batch jobs, no port): `platform-recsys` (ALS; GBDT ranker and Two-Tower when
  `ENABLE_GBDT` / `ENABLE_TWO_TOWER`) and `platform-finetune`. Locally:
  `docker compose --profile jobs run --rm platform-recsys` (or `platform-finetune`, CPU).
- **Schedules** (`platform-gitops/platform/`): recsys CronJob nightly `0 3 * * *` (03:00 UTC), after
  the featurestore materialization at 02:15; forecast CronJob `45 2 * * *` (after the analytics export); finetune CronJob weekly `0 4 * * 0` (Sun 04:00 UTC) on
  the GPU pool (one `nvidia.com/gpu`).
- **One registry**: MLflow Model Registry (`MLFLOW_TRACKING_URI=http://mlflow:5050`). Models
  `recsys-als`, `recsys-gbdt`, `recsys-two-tower`, `finetune-classifier`. Aliases `champion` (should
  be served) and `previous` (prior holder); audit in `gate.*` / `lineage.*` tags. Per-trainer
  registries are gone (ADR-0017 supersedes ADR-0014).
- **One gate**: `py-modelregistry`, run inside each trainer. Policies per model in
  `platform-core/packages/py-modelregistry/src/modelregistry/policies.yaml` (`primary`,
  `min_relative_improvement`, `guards`, `floors`; override path via `MODELREGISTRY_POLICIES`).
- **Two-phase**: `evaluate` (registers the version, tags `promotable`/`rejected`, moves no alias) →
  trainer publishes → `apply` (moves `champion`, old one becomes `previous`). Recsys publishes its
  generation between the two; finetune has no publish step and calls `submit` (= evaluate + apply).
- **Fail closed**: registry unreachable → nothing published, serving keeps the last champion. Each
  call times out at 10 s (12 s per operation). Exit codes: `0` done (a rejected candidate included),
  `1` registry unavailable or unexpected error, `2` usage/config/policy/gate error.
- **Operator verbs**: `python -m modelregistry promote <model> <version> [--force --reason TEXT]`,
  `python -m modelregistry rollback <model>` (swaps `champion` and `previous`).
- Never log user ids, interaction rows or per-user lists to MLflow — aggregates and model
  artifacts only.

## 6. Recipe — add a feature

**a) New field / RPC on an existing domain**
1. Edit the `.proto` in `platform-core/packages/proto`. Keep it **non-breaking**
   (add fields/RPCs; never renumber/remove). `buf lint` + `buf breaking` must pass.
2. Regenerate in every consumer of that package (`buf generate`; `npm run proto` in any one app for all three; `make proto` in `team-ai`).
3. Implement handler/service/repository in that one repo. Add a DB migration if a
   new column/table is needed.
4. Route it in `team-gateway` (add a forwarder method) + surface it in the app that owns the
   route: `team-frontend` (buyer), `team-frontend-seller` (`/seller`, `/sell`) or
   `team-frontend-admin` (`/admin`). The e2e entry goes in that app's `FEATURES.yaml`.

**b) New capability in an existing context** → a package in a service of that
context, with its own tables if it needs them. No new service.

**c) New service** (only when the decision rule below says so) → a new
directory `contexts/<context>/<name>` in the root Go module. Copy the shape of `contexts/audit/audit` (config, wiring, gRPC
transport, domain package, store with migrations), add its proto to platform-core, add a gateway
forwarder, and add the unit and its calls to `units.yaml`.

**Decision rule — new service or not (ADR-0020):** split only for a named reason
(unrelated scope, volatility, scaling, faults, security, growth) that outweighs the
reasons to keep together (one transaction, one workflow, shared domain code, shared
data); otherwise add a package to a service in the same context. A new table is not a
reason. Scaling *load* = run more instances of a service behind the gateway. Record a
split or a merge in an ADR.

## 7. Conventions

- **Proto-first, buf v2**, managed mode; STANDARD lint (except
  `ENUM_ZERO_VALUE_SUFFIX`), breaking check = FILE. All contract changes additive.
- **Go services mirror the FastAPI reference** template: reflection-based config
  with `env:`/`default:` struct tags + a `.env.example` drift gate; bootstrap
  Resources/lifecycle (pgxpool + health); gRPC transport + interceptors;
  in-process gRPC tests on ephemeral ports. `gofmt` + `go vet` + `go test` clean.
- **Go dependency pins** (the root `go.mod` and the modules of the units outside it, all `go 1.26`; do not bump without checking): franz-go
  `v1.22.1`, opensearch-go/v2 `v2.3.0`, golang-jwt/v5 `v5.2.2`, rs/cors `v1.11.0`,
  golang.org/x/time `v0.11.0`.
- **Frontend**: three Next.js 15 App Router apps (buyer `team-frontend` :3000,
  `team-frontend-seller` :3001, `team-frontend-admin` :3002;
  `fe-platform/docs/ADR/0006-three-apps-on-the-platform.md`, not the platform-core
  ADR-0006 on RS256). Each has Tailwind, Connect-ES v1, a server-only gateway module
  and per-request clients built with the caller's token from its own httpOnly cookie
  (`session`, `seller_session`, `admin_session`). Apps never import each other's
  code; shared UI, tokens, client and session come from the `@fe-platform/*`
  packages of the one npm workspace at the repo root (`npm ci` there, one
  `package-lock.json`; `fe-platform/docs/ADR/0009-one-npm-workspace.md`). A change to a
  shared package must keep all three apps green.
  Gate per app: `npm run check` (biome + tsc + token lint + vitest) and `npm run build`.
- **Financially sensitive** (payments / wallet / boost): **mock/placeholder only**
  — never implement real money movement.
- **Commits** authored as `Bùi Đăng phúc <95173128+buidangphuc@users.noreply.github.com>`, and
  end the commit message with:
  `Co-Authored-By: <your agent> <noreply@…>`.
  Commit per phase; don't push unless asked.

## 8. Mapping code before editing

Use **codegraph** MCP tools if available (`.codegraph/` present) to trace flow +
symbols before writing. Otherwise fall back to `rg`, `sed`, `nl`, and focused
tests. Don't reverse-engineer wiring from scratch — the ADRs + this map tell you
where things are.

## 9. Deliberately not built yet (open seams)

Still open: **real** payments/wallet/boost (mock only — policy §7), search
ranking + recommendation surfacing (waiting on data),
service-to-service **zero-trust** (mTLS / services reject non-gateway
`x-principal-*` — ADR-0010 adds the interim NetworkPolicy),
automated key-rotation scheduling.


## 9b. Spec-driven development (OpenSpec) — how to add a feature

New requirements flow through **OpenSpec** (`openspec/`), not ad-hoc.
Pipeline: `requirement → change → (code ∥ e2e) → gate → archive`, designed
so many changes/agents run in parallel (each change is an isolated
`openspec/changes/<id>/`).

- Propose: `/opsx:propose "<idea>"` (or author `openspec/changes/<id>/{proposal,tasks}.md` + `specs/<capability>/spec.md`); `openspec validate <id> --strict`.
- Build in parallel with the **`spec-dispatch`** skill: code track (per repo, obey rules §3) ∥ e2e track (**`spec-to-e2e`** skill → updates the owning repo's `FEATURES.yaml`, plus a `.feature` in `platform-e2e` for the scenarios only a running stack can prove).
- Before any commit/PR that touches code or config, run the **`docs-sync`** skill: every changed RPC, migration, env var, topic, port, route or target is reflected in the owner README (or listed under its Known gaps).
- Every `#### Scenario:` is proven at the lowest level that can prove it: e2e only for a capability's main journey, effects across services and real browser behaviour; everything else in a unit, component or integration test (levels in `openspec/config.yaml`). Gate before archive: `make -C platform-e2e spec-check CHANGE=<id>` (manifests valid + every change scenario has a green e2e, or names its lower test in a `**VERIFIED BY**:` line and its FEATURES entry is `not-testable` with that test under `tests:`) + `pytest` green + lint.
- Archive: `openspec archive <id>` folds the delta into `openspec/specs/`.
- Conventions for OpenSpec live in `openspec/config.yaml`; e2e conventions in `platform-e2e/AGENTS.md` + `platform-e2e/docs/FEATURE_MANIFEST.md`.

## 9c. ASDLC v2 (agentic SDLC)

- Process source of truth: [`docs/asdlc/ASDLC-v2.md`](docs/asdlc/ASDLC-v2.md) (10 phases, roles, decision engine, initiative workflow, test guard, human approval points). One-page start: [`docs/ONBOARDING.md`](docs/ONBOARDING.md).
- Config and profile (`solo` / `team`): `asdlc.config.yaml`; gates: `gates/`; scripts: `scripts/asdlc/`; agents/skills: `.claude/`.
- Skills: `initiative-plan` -> human lock -> `initiative-build` -> `feature-run`; `spec-clarify` before the lock; `release` for phase 8.
- The `implementer` subagent cannot edit test files (`.claude/hooks/guard-tests.sh`); only `test-author` / `e2e-author` do.
- **Superpowers scope:** the Superpowers plugin is enabled at project scope (`.claude/settings.json` `enabledPlugins`). Workers may use only `superpowers:test-driven-development`, `superpowers:systematic-debugging`, `superpowers:using-git-worktrees` and `superpowers:verification-before-completion`. Its `brainstorming`, `writing-plans`, `executing-plans`, `subagent-driven-development` and `finishing-a-development-branch` skills must not be used (even if its SessionStart hook suggests them): OpenSpec + `parallel-scrum` / `initiative-plan` own planning, so there is exactly one planning process.

## 10. Deeper docs

- `platform-core/docs/ARCHITECTURE.md` — the 3 rules + protocol-per-hop.
- `platform-core/docs/CONTEXT_MAP.md` — bounded contexts, calls, events and relationships; data in the root `units.yaml`.
- `platform-core/docs/UI_SYSTEM_DESIGN.md` — 3-tier design tokens, component taxonomy & Next.js SSR frontend architecture.
- `platform-core/docs/AGENT_GUIDE.md` — contract workflow + merge gate.
- `platform-core/docs/ADR/` — ADRs 0001 to 0021: async broker,
  auth, observability, search read-model, saga, zero-trust, model serving, Go services, bounded contexts, one proto source and more.
- Each repo's `README.md` + `.agents/*/SKILL.md` (where present).
