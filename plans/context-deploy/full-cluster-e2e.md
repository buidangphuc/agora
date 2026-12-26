# Full cluster and e2e before `healthy` in staging

Status: approved by the owner on 2026-12-26. Replaces the old package A10 ("e2e in `dev`") of [plan.md](plan.md).

## Decisions of the owner (2026-12-26)

1. The cluster runs the full set of services, in `dev` and in `staging`.
2. E2e runs in `staging`, when a context is promoted from `dev`. Data in `dev` gets dirty from local work, so a result there proves little.
3. Only the scenarios that the promoted context touches are run.
4. A failed scenario is run once more. Still red: the release goes back to the last healthy one.
5. The test client uses the public https hosts, with a certificate of our own.

## Target flow

    form deploy <context> staging
      -> release file "pending" -> ArgoCD -> pods ready
      -> e2e: the scenarios of the context, over https://*.staging.localtest.me
           green -> "healthy"
           red   -> failed ones once more -> still red -> last healthy release comes back, run is red

A rollback, a deploy to `dev` and a release of `platform` run no e2e.

## What "full" means

17 services with a chart file (6 run today), plus `search-indexer` and `analytics`.
Missing today: ai, listing, search, search-indexer, order, verification, payment, buyer, seller, engagement, chat, notification, analytics.
New stores: opensearch, minio, valkey, flipt.
Left out: eval, modelserve, tei-fake, qdrant (unless ai needs it to start), training, mlflow, langfuse, monitoring.
Their three or so scenarios stay on compose.

## Memory (Docker VM 11.7 GiB)

Measured on 2026-12-26 with every service in both environments: 6.0 GiB idle, at most 6.4 GiB while the whole suite runs in `staging`. So `dev` stays on during a promotion. The estimates from before:

| State | Idle | During e2e | E2e and a CI build |
|---|---|---|---|
| Today, 6 services in both | 2.4 measured | - | - |
| Full `dev` and full `staging` | about 7.8 | about 9 | 10 to 12.4, may not fit |
| Full `staging`, `dev` off | about 4.8 | about 6 | 7 to 9.4 |

Everything except the first row is estimated from one compose reading. A12 stops and measures.
A small `dev` beside a full `staging` is not possible: `staging` only takes what is healthy in `dev`.
If it gets tight, `dev` is switched off during a promotion. The code reads `dev` only from Git then; this was not tried.
`envs/common.yaml` caps every service at half a CPU and 256 MiB. Gateway and buyer need more.

## Which scenarios belong to a context

No new map. A scenario belongs to release R when a `FEATURES.yaml` entry that covers it sits in a unit of R or names a unit of R under `services`.
Edge runs everything. Three smoke scenarios always run.

| Release | Scenarios | | Release | Scenarios |
|---|---|---|---|---|
| identity | 53 | | ai | 14 |
| catalog | 63 | | analytics | 11 |
| ordering | 80 | | audit | 19 |
| payment | 36 | | buyer | 92 |
| growth | 38 | | seller | 26 |
| community | 20 | | admin | 21 |
| messaging | 21 | | edge | all 169 |

The gaps in `services` are closed, and `features.py --strict` keeps them closed. `services` names the units whose behaviour a scenario checks, not those that only prepare it.
The whole suite takes about 5 minutes on compose, so a full run on request stays cheap.

## Not runnable over public hosts

- Five mail scenarios read the mail with docker and SQL: they stay on compose.
- `chat/chat_live_push`: the live stream of the api host does not get the session cookie of the buyer host.
- `tracking/consent` and `tracking/loop_events` are expected red until the cookie defect is fixed (the consent and session cookies do not reach the api host).
The list with reasons is `e2e/not-on-the-cluster.yaml`. The run prints every scenario that it leaves out, with the reason.

## Packages

Each is one OpenSpec change and one draft PR, useful alone.

| # | Package | Size | Verify |
|---|---|---|---|
| A10 | **Built 2026-12-26.** `staging` can be tested: own CA and certificate for the hosts of `dev` and `staging` as default of ingress-nginx, made once by `cluster-up`, CA key in `~/.config/agora`; a seeded admin with a generated password; gateway limits and short windows for tests | M | https to `api.staging` works with the CA and fails without it, also after cluster down and up; about 7 scenarios for today's services are green by hand |
| A11 | **Built 2026-12-26.** The gate in `deploy.py`: after ArgoCD, before `healthy`, for promotions only; one rerun; own limit of 20 minutes; tests from the promoted commit; scenarios by the rule above; e2e venv of the deploy runner outside its checkout | M | A broken `growth` comes back to the last healthy release and the run names the scenario; a good one becomes healthy; a rollback runs no e2e |
| A12 | **Built 2026-12-26.** `ai` and `catalog`: Python in the CI, opensearch, minio, valkey with volumes, `search-indexer`. **Stop: measure memory of both environments, idle and beside a CI build** | L | A new listing is published and found by search in both environments |
| A13 | **Built 2026-12-26.** `verification`, `ordering`, `payment`: KYC bucket, flipt, mock payment | M | A KYC approval, a paid order and a refund over the API |
| A14 | **Built 2026-12-26.** `buyer` and `seller`: hosts in the build, CORS, ingress snippets, higher limits | M | Login and checkout in the browser over https |
| A15 | **Built 2026-12-26.** `community`, `messaging`, `analytics` | M to L | All runnable scenarios green twice in a row in `staging`; time and memory written down |
| A16 | **Built 2026-12-26.** Scenarios chosen by the rule above: gaps closed, option `--release`, a check in the `features` job against new gaps | S | Every release lists its scenarios; a scenario without owner fails the gate |

Order: as numbered. A11 comes before the services on purpose: from then on every new context enters `staging` through the gate.

## Rules inside A11

- An unchanged release that turns red stays `pending`. Today it would be restored to itself and marked healthy.
- A first release that turns red is removed again, because there is nothing to go back to and a `pending` one blocks the others.
- A run that hits its limit counts as red, and pytest with its browsers is stopped.
- The admin password goes from the Secret to pytest by the environment and is never printed.

## Payment in `staging`

The SDK refuses mock payment when `ENV=staging`. So `payment` alone gets `ENV: test` there (approved with the plan, built in A13).

## Risks

- UI scenarios of a newer commit can fail against an older `buyer` in `staging`. Then promote both in one call.
- Test data stays in `staging`: accounts, orders, audit rows. Names are random, so runs do not clash.
- A deploy and a CI build can run at the same time and slow the tests down. The rerun covers short delays only.
- Each new store or service adds start time to `cluster-up`.

## Tried so far

Three API scenarios for today's services ran against `dev` through a port-forward on 2026-12-26: 9 of 9 green, 8 to 10 s per round. With A10, seven scenarios for today's services ran in `staging` over its public hosts: green in every round, 13 to 18 s each, also after the cluster was stopped and started.
