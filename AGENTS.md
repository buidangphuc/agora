# AGENTS.md — Marketplace

Portable working guide for any coding agent (Antigravity, Claude Code, Cursor,
Codex, …) opening this workspace. It is the **map**: where code lives, the rules
you must not break, and the recipe for adding features. Read this first.

> Single source of truth for architecture is `docs/architecture/` +
> `docs/adr/`. This file summarizes and points there — when a rule
> changes, edit the doc/ADR, not just this file.

---

## 1. What this is

An **AI-first marketplace** (Shopee-like) in **one git repository** of independently built units, one directory
each. [`units.yaml`](units.yaml) is the only list of them: path, name, port, database, calls, risk. "Repo" below
means the directory of a unit.

| Directory | What |
|---|---|
| `contexts/<context>/<unit>`, `edge/` | services and jobs, in **twelve bounded contexts**; the gateway is the edge |
| `apps/`, `packages/` | the four web apps; the shared web, Go and Python packages |
| `contracts` | the gRPC contract, the only place for `.proto` files |
| `e2e` | the e2e platform |
| `compose.yaml`, `infra/` | the local stack (`infra/compose`), dashboards (`infra/observability`), the cluster (`infra/gitops`, `infra/cluster`) |
| `tools/` | gates and process scripts (`asdlc`, `gates`), local environments (`devenv`), demo data (`seed`) |
| `docs/`, `openspec/`, `plans/`, `BACKLOG.md` | rules and ADRs, specs, active initiatives, open points without a plan |

Read [`docs/architecture/CONTEXT_MAP.md`](docs/architecture/CONTEXT_MAP.md) before adding a unit or a call between
units. Services talk **gRPC**. Browsers reach services only through one edge (`gateway`). The write side emits
**Kafka** events; a separate read-side service consumes them (CQRS).

```
browser ─▶ buyer, seller, admin, shipping (Next.js SSR) ─▶ gateway (Connect edge) ─gRPC─▶ services

   listing ──(Kafka: listing.events)──▶ search (OpenSearch read-model)
```

## 2. The units (all exist and run)

| Repo | Lang | Role | gRPC port |
|---|---|---|---|
| **contracts** | — | The gRPC contract: `.proto` files, `buf.yaml`, the one Go codegen template, compatibility tests | — |
| **gitops** | — | Desired state of the cluster (`infra/gitops`): one chart, one settings file per service, raw manifests | — |
| **e2e** | Python | pytest-bdd + Playwright E2E platform (POM, per-scenario World, tag-driven API seeding); drives buyer :3000, seller :3001, admin :3002 and shipping :3004 via the gateway :8080 | — |
| **identity** | Go | Register/login, issues RS256 JWT + serves JWKS (:50063), role→scopes, password reset | :50053 |
| **listing** | Go | Listing write-model + owner enforcement, emits Kafka events | :50051 |
| **search** | Go | Consumes `listing.events`, `order.events` and `engagement.events` → OpenSearch; search/suggest (read-model), saved searches | :50052 |
| **engagement** | Go | Favorites, wishlist, collections, stats, reviews, Q&A, disputes, reports, follows, loyalty | :50054 |
| **order** | Go | Distributed Saga purchase, cart, SPX shipment & RMA returns | :50055 |
| **payment** | Go | Mock payment transactions, refund & seller wallet payouts | :50056 |
| **chat** | Go | Buyer-seller chat threads & real-time messaging | :50057 |
| **notification**| Go | In-app notification center | :50058 |
| **gateway** | Go | Connect edge: verify JWT once, rate-limit/CORS, forward to services | :8080 (HTTP) |
| **buyer** | TS | Next.js 15 App Router SSR; buyer app: consumer home, shopping, account + auth; `session`/`agora_refresh` cookies; no `/seller` or `/admin` route and no link to admin; "Kênh Người Bán" opens the seller app at `/login?next=/seller` | :3000 |
| **seller** | TS | Next.js 15 seller app: `/seller` centre, `/sell`, seller login (`?next=`) with its own `seller_session`/`seller_refresh` session, seller onboarding for a signed-in account without `listing.write`, an access-denied page for a restricted one, logout clears only `seller_*` (FE-0006) | :3001 |
| **admin** | TS | Next.js 15 admin app on its own host (FE-0006): moderation, held referral rewards, users, audit, cockpit, platform vouchers, flash-sale campaigns, seller plans (read only); login (`?next=`) without registration, `admin_session`/`admin_refresh` (sameSite strict, short TTL), "Không có quyền" on a page whose permission the person lacks, a `/label` page for the `labeler` role, logout clears only `admin_*`, noindex; neither the buyer nor the seller app routes or links to it | :3002 |
| **shipping** | TS | Next.js 15 app of the carrier Chuồn Chuồn on its own host (ADR-0028): parcels per state, list and detail, moves of one or many parcels, incidents; login without registration, `shipping_session`/`shipping_refresh` (sameSite strict, short TTL), needs `shipment.view` to read and `shipment.edit` to move, noindex | :3004 |
| **web** | TS | AI-ready frontend platform (config, tokens, ui, contract, gateway-server, session, analytics, checks, Next.js app template). Member, with the four apps, of the one npm workspace at the repo root (`docs/frontend/adr/FE-0009-one-npm-workspace.md`) | — |
| **ai** | Python | FastAPI + gRPC AI service (AIService, ChatService, RecommendationService; :50060 gRPC) | :8000 |
| **analytics** | Go | Consumes `analytics.events`, `order.events`, `listing.events` and `engagement.events` (and `identity.events` for erasure) into the analytics warehouse (DuckDB) and serves the read-only `AnalyticsQueryService` (seller funnel, revenue, forecast, admin reports); `ga4-relay` worker sends purchases to GA4 | :50059 |
| **promotion** | Go | Shop/platform vouchers + flash-sale campaigns; checkout redemption (reserve→commit/release) | :50061 |
| **referral** | Go | Referral codes, invite tracking and rewards; short share links (`SharingService`, ADR-0022) (owns its DB) | :50062 |
| **verification** | Go | Seller/user KYC verification submissions (owns its DB) | :50064 |
| **shop** | Go | The shop of a seller: name, slug, sending place, status (owns `shop_db`, ADR-0026) | :50068 |
| **logistics** | Go | Parcels of Chuồn Chuồn: moves, history, collected cash, `logistics.events` (owns `logistics_db`, ADR-0028) | :50069 |
| **audit** | Go | Audit event log (owns its DB) | :50066 |
| **eval** | Go | LLM eval labeling: Langfuse trace snapshots, blind labeling batches, labeler reliability, judge agreement and write-back, review items, buyer feedback, L1 run history; `eval_dash` read views for dashboards (owns `eval_db`) | :50067 (metrics HTTP 9467) |
| **recsys** | Python | Offline trainer (ALS, GBDT ranker, Two-Tower) + candidate indexing (owns a Qdrant collection and the `recs:*` keys in Redis, no DB); two Kafka consumers: `recsys-nearline` and `recsys-erasure` | — |
| **modelserve** | Python | Internal ML model serving router + Hugging Face TEI / vLLM runtime integration (ADR-0011) | :8100 (router HTTP) |
| **finetune** | Python | Learning project: LLM fine-tune pipeline imported from MLOps (Qwen2.5-0.5B on AG News); gated training job, its weekly schedule suspended, publishing `finetune-classifier` to the shared registry; no consumer | — |
| **featurestore** | Python | Batch job (`python -m featurestore materialize`) that turns warehouse Parquet exports into an offline snapshot and Redis online features; not a server (no port, proto, events or DB) | — |
| **langfuse-setup** | Python | Langfuse bootstrap and experiment CLI (`python -m langfuse_setup bootstrap`, `experiment`), LLM-judge evaluator prompts and the `chat-mock` dataset; the Langfuse stack itself is the compose profile `langfuse` in `infra/compose` (ADR-0019) | host :3030 (Langfuse UI) |
| **forecast** | Python | Nightly batch job (`python -m forecast run`) that reads the `order_facts.parquet` export and writes p10/p50/p90 per listing to Redis DB 3 (`fc:v1:*`); not a server (no port, proto, events or DB) | — |

Shared Go packages (not a service): **`packages/go`** — config, logging, auth, Kafka, Postgres and gRPC wiring of every Go
service, plus the generated contract in `packages/go/gen` (gitignored). They are source of the one root Go module (`go.mod`,
ADR-0023), like every unit under `contexts/`, `edge/gateway` and the tests of `contracts`.

Shared library (not a service): **`packages/python/modelregistry`** (package
`modelregistry`) — the MLflow registry client + publish gate that every trainer runs in-process
(ADR-0017). See §5b.

## 3. The rules you must not break

1. **Frontend/BFF talks only to the Gateway.** Never call a service directly. The
   frontend holds no business logic — UI shaping only.
2. **Gateway routes + orchestrates; holds no business logic.** It knows *who to
   call* and *deadlines*, not *what the answer is*. It verifies auth **once** and
   forwards a resolved principal downstream. Allowed edge policy is coarse and
   per-procedure only: not routing internal RPCs (501), a required scope such as
   `insight.view` (`edge/gateway/internal/edge/policy.go`), header validation and error
   sanitising. Ownership and resource-level checks stay in the owning service,
   which remains authoritative even where the edge also gates.
3. **Each service owns its DB.** No service holds another's DB connection string.
   Need another service's data? Call its gRPC — never join across DBs. A new
   synchronous call between units is declared in `units.yaml`
   (ADR-0020); `tools/asdlc/repo_doctor.py` fails on an undeclared one.
4. **Contract is source of truth.** A message/RPC is defined only in
   `contracts`. Never hand-edit generated code. A proto change
   is its own versioned PR that affects everyone — don't fork the
   contract to suit one service.
5. **Kafka is the only broker** (ADR-0002): state-change **events** → Kafka topic
   `<domain>.events` (key = aggregate id), wrapped in
   `platform.events.v1.EventEnvelope`. Scheduled work is a batch job
   or a ticker in the owning service, not a queue message.
6. **Admin mutations audit first, fail closed.** Every call allowed by a staff
   permission or by the owner's right (promotion vouchers and campaigns:
   `voucher.edit`, `campaign.edit`; `identity` staff: `staff.manage`; order:
   `order.edit`, `order.force_cancel`, `return.decide`, `cod_flag.decide`; `verification`: `kyc.open_document`,
   `kyc.decide`; `identity` accounts: `user.set_status`; `listing`:
   `moderation.decide`; `engagement`: `report.decide`, `review.hide`, `dispute.decide`; `referral`: `referral.decide`; `logistics`: `shipment.edit`), to a
   catalogued admin mutation RPC writes an `audit` event first (`AuditService.WriteAuditEvent`, action
   `<entity>.<verb>`, catalogue in `audit.proto`), including an admin who owns
   the resource. The write goes via the service's own service principal holding
   `audit.write` (never the caller's principal). If the audit write fails, the
   RPC returns `Unavailable` and makes no change. A caller without that right (e.g. a seller acting on their own order) is never audited. Opening an order that is not one's own (`order.view`) is audited as `order.staff_view` in the same way, and reading the address of an order for delivery (`shipment.view`) as `order.delivery_view`.

## 4. How the pieces wire

- **Auth (ADR-0003 + ADR-0006).** `identity` signs an **RS256** JWT (roles:
  admin/staff/labeler/seller/buyer → scopes, plus for staff the permissions of their
  groups, ADR-0027; `order` and the gateway ask for these permissions, such as
  `order.view` or `return.decide`; the scopes `admin`, `order.admin` and
  `promotion.admin` are given to nobody, and the role `admin` only marks the owner, who holds the whole catalogue) with a private key it alone holds, and publishes
  its public key(s) at `GET /.well-known/jwks.json` (:50063). `gateway` is
  the **only** JWT verifier: it fetches + caches identity's JWKS and verifies the
  bearer by `kid` (holding **no** signing secret), resolves a
  `Principal{id,type,scopes}`, and forwards it to services as trusted
  `x-principal-{id,type,scopes}` gRPC metadata, all rebuilt each hop, so a client
  cannot spoof them. The identity RPCs that need the session (password change, hand-off, become seller, account
  deletion) also get `x-principal-sid` from the token's `sid`. Anonymous → public scopes. Services trust the forwarded
  principal and gate RPCs with scope checks (`RequireScopes`). Identity reads
  `JWT_PRIVATE_KEY`+`JWT_KID` (the Secret `identity-env`, identity only); the gateway reads only
  `JWKS_URL`. There is no shared `JWT_SECRET`.
- **CQRS (ADR-0005).** `listing` is the write-model (source of truth). On
  create/update/delete it publishes a `ListingChanged` event, and on a stock change a
  `ListingStockChanged` event, to Kafka `listing.events` through its outbox. `search` consumes and upserts/deletes into OpenSearch —
  a rebuildable read-model (replay the topic to rebuild; it holds nothing the
  events don't carry). Search is hybrid by default:
  lexical plus semantic (k-NN on embeddings from modelserve), fused by RRF; without embeddings it answers with the lexical part only. The embeddings of the compose stack come from a
  deterministic fake (`tei-fake`). See `contexts/catalog/search/README.md`.
- **Proto distribution (ADR-0021).** `.proto` files live only in `contracts`.
  All Go units share `packages/go/gen`, which `make proto` writes from `contracts/buf.gen.yaml` for the whole contract.
  Every other consumer reads them there, lists the packages it uses, and generates **in its own tree**: the four apps
  share `packages/web/contract` (`paths` in its `buf.gen.yaml`), `ai` runs `scripts/gen_proto.py` (`PACKAGES`). Generated code is gitignored.
  `tools/asdlc/repo_doctor.py` fails on a second copy.

## 5. Local run

Go tests and `buf` run on the host (commands in `docs/agents/project.md`).
Infra and services run as the compose project `agora`, on the network `agora_default`.

```bash
# 0. everything at once, from the repo root (compose.yaml includes infra/compose/infra.yaml and services.yaml)
docker compose up -d --build
#    traces, metrics and the Kafka UI are off by default:
OTEL_ENABLED=true docker compose --profile observability up -d

# 1. infra only: name what you need
docker compose up -d postgres redis qdrant redpanda opensearch

# 2. one service with its dependencies
docker compose up -d --build <unit id>

# 3. a web app from source
cd apps/buyer && npm run dev      # http://localhost:3000
cd apps/seller && npm run dev     # http://localhost:3001
cd apps/admin && npm run dev      # http://localhost:3002
cd apps/shipping && npm run dev   # http://localhost:3004

# 4. seed demo data through the gateway
tools/seed/seed-marketplace.sh
```

Ports: gateway `:8080`, buyer app `:3000`, seller app `:3001`, admin app `:3002`, shipping app `:3004`, listing `:50051`, search `:50052`,
identity `:50053`, engagement `:50054`, order `:50055`, payment `:50056`, chat `:50057`, notification `:50058`, analytics `:50059`,
ai `:50060` (gRPC; HTTP `:8000`, host port 8001), promotion `:50061`, referral `:50062`, verification `:50064`, audit `:50066`, eval `:50067`, shop `:50068`, logistics `:50069`. Modelserve router: `:8100`.
Of the services only the gateway, the apps and `ai` have a host port. Infra: postgres `5432`, redis `6379`, minio `9000/9001`, flipt `8083`, qdrant `6333/6334`, redpanda `19092` (host),
opensearch `9200`, otel-collector `4317` and Grafana `3003` (compose profile `observability`, off by default), MLflow `5050` (backed by `postgres-mlflow`, which has
no host port — reach it only from the compose network), Langfuse `3030` (compose profile `langfuse`, off by default).

Gateway env (main settings; all of them in `edge/gateway/.env.example`): `GRPC_PORT` (the HTTP edge port, 8080), `UPSTREAM_{AI,ANALYTICS,AUDIT,CHAT,EVAL,
ENGAGEMENT,IDENTITY,LISTING,NOTIFICATION,ORDER,PAYMENT,PROMOTION,RECOMMENDATION,REFERRAL,
SEARCH,VERIFICATION}_ADDR`, `JWKS_URL`, `RATE_LIMIT_RPS/BURST`, `CORS_ORIGINS`, `TRUSTED_PROXIES`,
`KAFKA_BROKERS`, `OTEL_EXPORTER_OTLP_ENDPOINT`. (No shared `JWT_SECRET` — ADR-0006 made the gateway
a verify-only party that holds no signing material; it fetches identity's JWKS.)

## 5b. Training & model registry (ADR-0017)

- **Trainers** (batch jobs, no port): `recsys` (ALS; GBDT ranker and Two-Tower when
  `ENABLE_GBDT` / `ENABLE_TWO_TOWER`) and `finetune`. Locally:
  `docker compose --profile jobs run --rm recsys` (or `finetune`, CPU).
- **Schedules** (`infra/gitops/platform/`): recsys CronJob nightly `0 3 * * *` (03:00 UTC), after
  the featurestore materialization at 02:15; forecast CronJob `45 2 * * *` (after the analytics export); finetune CronJob weekly `0 4 * * 0` (Sun 04:00 UTC), suspended, on
  the GPU pool (one `nvidia.com/gpu`).
- **One registry**: MLflow Model Registry (`MLFLOW_TRACKING_URI=http://mlflow:5050`). Models
  `recsys-als`, `recsys-gbdt`, `recsys-two-tower`, `finetune-classifier`. Aliases `champion` (should
  be served) and `previous` (prior holder); audit in `gate.*` / `lineage.*` tags. Per-trainer
  registries are gone (ADR-0017 supersedes ADR-0014).
- **One gate**: `modelregistry`, run inside each trainer. Policies per model in
  `packages/python/modelregistry/src/modelregistry/policies.yaml` (`primary`,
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
1. Edit the `.proto` in `contracts`. Keep it **non-breaking**
   (add fields/RPCs; never renumber/remove). `buf lint` + `buf breaking` must pass.
2. Regenerate (`make proto` at the root for all Go units and apps; `ai` generates its own before its tests).
3. Implement handler/service/repository in that one repo. Add a DB migration in
   `contexts/<context>/migrations/<unit>` if a new column/table is needed.
4. Route it in `gateway` (add a forwarder method) + surface it in the app that owns the
   route: `apps/buyer`, `apps/seller` (`/seller`, `/sell`) or
   `apps/admin` (`/admin`); the shipping app has its own, `apps/shipping`. The e2e entry goes in that app's `FEATURES.yaml`.

**b) New capability in an existing context** → a package in a service of that
context, with its own tables if it needs them. No new service.

**c) New service** (only when the decision rule below says so) → a new
directory `contexts/<context>/<name>` in the root Go module. Copy the shape of `contexts/audit/audit` (config, wiring, gRPC
transport, domain package, store), put its SQL in `contexts/<context>/migrations/<name>`, add its proto to `contracts`, add a gateway
forwarder, and add the unit and its calls to `units.yaml`. `dev` and `staging` run every service of the chart, so it also needs
settings in both, a `ci.yaml` and a place in the forms. The skill `new-go-service` has the list and the test behind each line.

**Decision rule — new service or not (ADR-0020):** split only for a named reason
(unrelated scope, volatility, scaling, faults, security, growth) that outweighs the
reasons to keep together (one transaction, one workflow, shared domain code, shared
data); otherwise add a package to a service in the same context. A new table is not a
reason. ADR-0026 adds responsibility as a reason: a named person, its own rate of change and an identifier of its own. Scaling *load* = run more instances of a service behind the gateway. Record a
split or a merge in an ADR.

## 6b. Contract workflow

Needs `buf` (`brew install bufbuild/buf/buf`) and Docker. From the repository root:

```bash
make proto   # generate for every Go unit and app (output is gitignored)
```

- Never copy a `.proto` file into a unit, and never edit generated code: list the packages you use, and the ones they
  import, in the `buf.gen.yaml` that serves the unit, then regenerate (ADR-0021).
- Do not change the contract to suit one service. A contract change is its own PR, versioned, and affects everyone. If you
  needed one you could not make, say so in the PR.
- Before a PR: `git push`. It waits for the CI and refuses a red commit ([ci.md](docs/asdlc/ci.md)). The CI starts no store, so after a change of
  SQL, locks, migrations or money also run `make check UNIT=<unit directory>`.

## 7. Conventions

- **Proto-first, buf v2**, managed mode; STANDARD lint (except
  `ENUM_ZERO_VALUE_SUFFIX`), breaking check = FILE. All contract changes additive.
- **Go services share `packages/go`** (ADR-0016, ADR-0023): reflection-based config
  with `env:`/`default:` struct tags + a `.env.example` drift gate; bootstrap
  Resources/lifecycle (pgxpool + health); gRPC transport + interceptors;
  in-process gRPC tests on ephemeral ports. `gofmt` + `go vet` + `go test` clean.
- **Go dependency pins** (the root `go.mod`, `go 1.26`, one version for every unit; do not bump without checking): franz-go
  `v1.22.1`, opensearch-go/v2 `v2.3.0`, golang-jwt/v5 `v5.2.2`, rs/cors `v1.11.0`,
  golang.org/x/time `v0.15.0`.
- **Frontend**: four Next.js 15 App Router apps (`buyer` :3000, `seller` :3001,
  `admin` :3002, `shipping` :3004; `docs/frontend/adr/FE-0006-three-apps-on-the-platform.md`). Each has Tailwind, Connect-ES v1, a server-only gateway module
  and per-request clients built with the caller's token from its own httpOnly cookie
  (`session`, `seller_session`, `admin_session`, `shipping_session`). Apps never import each other's
  code; shared UI, tokens, client and session come from the `@fe-platform/*`
  packages of the one npm workspace at the repo root (`npm ci` there, one
  `package-lock.json`; `docs/frontend/adr/FE-0009-one-npm-workspace.md`). A change to a
  shared package must keep all four apps green.
  Gate per app: `npm run check` (biome + tsc + token lint + import boundaries + vitest) and `npm run build`.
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

Still open: **real** payments/wallet/boost (mock only — policy §7),
service-to-service **zero-trust** (mTLS / services reject non-gateway
`x-principal-*` — the interim NetworkPolicy of ADR-0010 is in the chart but switched on only for `ai`),
automated key-rotation scheduling. The full list of open work is `BACKLOG.md`.


## 9b. Spec-driven development (OpenSpec) — how to add a feature

New requirements flow through **OpenSpec** (`openspec/`), not ad-hoc.
Pipeline: `requirement → change → (code ∥ e2e) → gate → archive`, designed
so many changes/agents run in parallel (each change is an isolated
`openspec/changes/<id>/`).

- Propose: `/opsx:propose "<idea>"` (or author `openspec/changes/<id>/{proposal,tasks}.md` + `specs/<capability>/spec.md`); `openspec validate <id> --strict`.
- Build in parallel with the **`spec-dispatch`** skill: code track (per repo, obey rules §3) ∥ e2e track (**`spec-to-e2e`** skill → updates the owning repo's `FEATURES.yaml`, plus a `.feature` in `e2e` for the scenarios only a running stack can prove).
- Before any commit/PR that touches code or config, run the **`docs-sync`** skill: every changed RPC, migration, env var, topic, port, route or target is reflected in the owner README (or listed under its Known gaps).
- Every `#### Scenario:` is proven at the lowest level that can prove it: e2e only for a capability's main journey, effects across services and real browser behaviour; everything else in a unit, component or integration test (levels in `openspec/config.yaml`). Gate before archive: `make -C e2e spec-check CHANGE=<id>` (manifests valid + every change scenario has a green e2e, or names its lower test in a `**VERIFIED BY**:` line and its FEATURES entry is `not-testable` with that test under `tests:`) + `pytest` green + lint.
- An e2e scenario needs an `automated` entry whose `services` name the units whose behaviour it checks, not those that only prepare it: they choose the scenarios of a release (`e2e/docs/FEATURE_MANIFEST.md`).
- Which test types belong to which phase, and which are not in place yet: `docs/asdlc/ASDLC-v2.md` section 7a.
- Archive: `openspec archive <id>` folds the delta into `openspec/specs/`.
- Conventions for OpenSpec live in `openspec/config.yaml`; e2e conventions in `e2e/AGENTS.md` + `e2e/docs/FEATURE_MANIFEST.md`.

## 9c. ASDLC v2 (agentic SDLC)

- Process source of truth: [`docs/asdlc/ASDLC-v2.md`](docs/asdlc/ASDLC-v2.md) (10 phases, roles, gates, waves, human approval points). One-page start: [`docs/ONBOARDING.md`](docs/ONBOARDING.md).
- **Rules by phase:** [`docs/asdlc/README.md`](docs/asdlc/README.md#2a-rules-by-phase), section 2a, lists every rule, what enforces it and what happens when it is broken. Read the table of your phase first.
- **After a merge:** the CI builds, releases `dev` and runs its e2e. `staging` is off and is used only to prepare a deploy to production: [`docs/asdlc/release.md`](docs/asdlc/release.md), skill `release`.
- Config and profile (`solo` / `team`): `asdlc.config.yaml`; scripts: `tools/asdlc/`; agents/skills: `.claude/`.
- An approved plan in `plans/<id>/` is built wave by wave with the skill `wave-build`; its agents follow `.claude/skills/wave-build/RULES.md`.
- Other skills: `spec-clarify` before a change is built, `release` for phase 8. By task: `proto-change` (contract), `new-go-service`, `web` (`packages/web`), `spec-to-e2e`, `spec-dispatch`, `docs-sync`, `repo-doctor`.
- **Superpowers scope:** the Superpowers plugin is enabled at project scope (`.claude/settings.json` `enabledPlugins`). Workers may use only `superpowers:test-driven-development`, `superpowers:systematic-debugging`, `superpowers:using-git-worktrees` and `superpowers:verification-before-completion`. Its `brainstorming`, `writing-plans`, `executing-plans`, `subagent-driven-development` and `finishing-a-development-branch` skills must not be used (even if its SessionStart hook suggests them): plans in `plans/<id>/` and OpenSpec own planning, so there is exactly one planning process.

## 10. Deeper docs

- `docs/architecture/ARCHITECTURE.md` — the 3 rules + protocol-per-hop.
- `docs/architecture/CONTEXT_MAP.md` — bounded contexts, calls, events and relationships; data in the root `units.yaml`.
- `docs/architecture/UI_SYSTEM_DESIGN.md` — 3-tier design tokens, component taxonomy & Next.js SSR frontend architecture.
- `docs/architecture/` also has `DATA_ARCHITECTURE.md`, `SECURITY_AND_RELIABILITY.md`, `CONTRACT_VERSIONING_GUIDE.md` and
  `TAG_CLASSIFIER_AND_FILTER_ENRICHMENT.md`.
- `docs/adr/` — the ADRs: async broker, auth, observability, search read-model, saga, zero-trust, model serving, Go services,
  bounded contexts, one proto source and more. The first lines of each give its status.
- `infra/compose/README.md` (local infra, ports, databases), `infra/gitops/README.md` (settings of the environments, Secrets) and
  `infra/cluster/README.md` (cluster, CI, releases).
- Each unit's `README.md`.
