# Agora

An AI-first marketplace in one repository: buyers shop, sellers run their shops, and admins keep the place safe.
Search, recommendations, a shopping assistant and demand forecasts are part of the product, not add-ons.

Agora is not in production and holds no real data. Payments and AI answers run on local stand-ins by default, and no email
is sent, so the whole system starts on one machine without any account or key.

## What it does

| For | Features |
|---|---|
| Buyers | search by words and by meaning, product pages, cart and checkout with several shops, vouchers and flash sales, order tracking, returns and disputes, reviews, chat, a shopping assistant, recommendations |
| Sellers | shop and product management, orders and shipping, vouchers and flash sales, plans and ads, a wallet with payouts, identity checks (KYC), sales figures and a demand forecast |
| Admins | listing moderation, reports and disputes, user enforcement, KYC review, platform vouchers and campaigns, orders, returns and COD flags, staff accounts and staff groups, an audit log, a service cockpit, labelling of AI answers |

## Architecture

```mermaid
flowchart LR
  B["Browser"] --> A["buyer · seller · admin · shipping<br/>Next.js apps"]
  A --> G["gateway<br/>the only entry to the services"]
  G -->|gRPC| S["Go services<br/>one database each"]
  G -->|gRPC| AI["ai<br/>assistant, recommendations"]
  S -->|outbox| K[("Kafka")]
  K --> R["search"]
  K --> N["notification"]
  K --> W["analytics warehouse"]
  W --> M["feature store, recommender,<br/>forecast (batch jobs)"]
  M --> AI
```

The code is split into twelve bounded contexts. A context is one language and one data boundary.

| Context | Units |
|---|---|
| Identity & Trust | `identity`, `verification` |
| Catalog & Discovery | `listing`, `search` |
| Shop | `shop` |
| Logistics | `logistics` |
| Ordering | `order` |
| Payment | `payment` |
| Promotion & Growth | `promotion`, `referral` |
| Community | `engagement` |
| Messaging | `chat`, `notification` |
| AI | `ai`, `eval`, `modelserve`, `recsys`, `featurestore`, `finetune`, `langfuse-setup` |
| Analytics | `analytics`, `forecast` |
| Audit | `audit` |

Services call each other over gRPC and publish events to Kafka. No service reads another service's database.
[`units.yaml`](units.yaml) is the only list of units, with their ports, databases and allowed calls. Read more in the
[architecture](docs/architecture/ARCHITECTURE.md), the [context map](docs/architecture/CONTEXT_MAP.md) and the
[decisions](docs/adr).

## Run it

You need Docker with Compose, Go 1.26, [buf](https://buf.build) and Node.js 22.12 or newer. The full stack is 35
containers and uses about 6 GB of memory after the start; give Docker at least 10 GB. The first build uses every core
for some minutes. Put `COMPOSE_PARALLEL_LIMIT=4` in front of the command to keep the machine usable.

```bash
npm ci --ignore-scripts           # the web workspace
make proto                        # code of the gRPC contract for services and apps (not in git)
docker compose up -d --build      # databases, Kafka, search, every service and app
tools/seed/seed-marketplace.sh    # 3 demo shops with 10 products each
```

| Open | Address | Sign in |
|---|---|---|
| Buyer app | http://localhost:3000 | register an account |
| Seller app | http://localhost:3001 | `shop_dienmay` / `pass123` after the seed |
| Admin app | http://localhost:3002 | `admin@agora.test` / `admin-dev-password-123` |
| Shipping app | http://localhost:3004 | `shipping@agora.test` / `shipping-dev-password-123`, made by `tools/seed/seed-marketplace.sh` |
| Gateway | http://localhost:8080 | |

These passwords exist only for local use.

```bash
docker compose logs -f order                                          # follow one service
OTEL_ENABLED=true docker compose --profile observability up -d        # add Grafana (:3003), Jaeger (:16686), Prometheus
docker compose --profile '*' down                                     # stop, keep the data
docker compose --profile '*' down -v                                  # stop and delete the data
```

Ports, databases and settings of the stack: [`infra/compose/README.md`](infra/compose/README.md).

## Work on it

| Task | Command |
|---|---|
| Test a Go service | `make test UNIT=contexts/ordering/order` |
| Check a Go service (vet, lint, tests, settings) | `make check UNIT=contexts/ordering/order` |
| Test a web app | `cd apps/buyer && npx vitest run` |
| Check a web app | `cd apps/buyer && npm run check` |
| The CI of the branch, then the push to GitHub | `git push` |
| End-to-end tests | see [`e2e/README.md`](e2e/README.md) |

The CI runs in the Gitea of this machine ([`docs/asdlc/ci.md`](docs/asdlc/ci.md)). Commands for the Python units are in
[`docs/agents/project.md`](docs/agents/project.md).

## Where things are

| Directory | Content |
|---|---|
| `apps/` | the four web apps |
| `contexts/` | services and jobs, by bounded context |
| `edge/gateway` | the gateway |
| `contracts/` | the gRPC contract, the only place for `.proto` files |
| `packages/` | shared Go, web and Python code |
| `e2e/` | end-to-end tests in the browser and through the API |
| `infra/` | local stack, dashboards, Kubernetes manifests, local cluster |
| `tools/` | the gate, local environments, demo data |
| `openspec/` | the requirements of every capability, and the history of changes |
| `plans/` | one folder per initiative |
| `docs/` | architecture, decisions, runbooks, process |

Every service, job and app has its own README with its interface, settings and known gaps.

## Read next

- [`AGENTS.md`](AGENTS.md): the rules for people and coding agents, and how to add a feature.
- [`docs/asdlc/README.md`](docs/asdlc/README.md): how AI agents build this repository, and the gates that keep them honest.
- [`BACKLOG.md`](BACKLOG.md): what is not built yet and what it waits for. [`plans/after-track-d`](plans/after-track-d/plan.md): what is being built now.
- [`docs/runbooks`](docs/runbooks): alerts, rollback and key changes.
