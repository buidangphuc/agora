# e2e

Python end-to-end test **platform** for the marketplace monorepo, built on **pytest-bdd +
Playwright** (sync API). It is a test runner, not a service: it owns no database, serves no
RPCs and publishes no events. It is not deployed. It runs on the host. Feature teams plug in scenarios; the platform also hosts
the repo-wide coverage gates (`FEATURES.yaml`, `spec-check`).

Design is ported from the `bds-qa-e2e-web` Cucumber+Playwright suite: Page Object Model, a
per-scenario World, page/service factories, tag-driven API seeding and env-based config.

## What it drives (contract)

- **UI**: `buyer` (Next.js, `BASE_URL`, default `http://localhost:3000`) `seller` (`SELLER_BASE_URL`, default `http://localhost:3001`) `admin` (`ADMIN_BASE_URL`, default `http://localhost:3002`) and `shipping` (`SHIPPING_BASE_URL`, default `http://localhost:3004`).
- **API (seeding, hybrid auth, probes)**: `gateway` Connect/JSON (`GATEWAY_URL`, default
  `http://localhost:8080`). Endpoint paths are in `src/constants/gateway_endpoints.py`; clients
  are in `src/api/`. The gateway enforces authorization; the tests only probe it (for example
  cross-user access checks).
- **Flipt** (`FLIPT_URL`): the operations suite turns `checkout-enabled` off and on (`flipt_flow.py`).
- **Docker CLI** on the host: only the operations suite stops or recreates containers (see below).

Data: none (test accounts and listings are created through the gateway; fixtures are in `test-data/`).

## Two suites

- **e2e** (the default) runs after a deploy, over the public hosts. No scenario stops, recreates or reconfigures a service.
- **Operations suite** (`tests/e2e/features/ops`, marker `ops`, 7 scenarios) runs on request: recovery of the gateway, the checkout
  kill-switch, telemetry in the cockpit, dashboards on a fresh Grafana, judge verdicts in Langfuse, the labelling queue
  of eval. pytest leaves it out unless `-m` selects it by `ops` (`conftest.py`).

## Test lanes

Markers are registered in `pyproject.toml` (`--strict-markers`: an unregistered tag
fails collection). Select with `pytest -m <marker>`.

| Lane | Command | Notes |
|---|---|---|
| Wiring check | `make collect` | `pytest --collect-only`, no browser, no stack needed |
| Smoke | `make smoke` | `@smoke`, headless, JUnit + self-contained HTML report in `test-results/` |
| Personas | `make buyer`, `make seller`, `make auth`, `make wap` | `wap` = smoke with `DEVICE='iPhone 12'` |
| Full, serial | `make test` | Everything except the operations suite, one worker, with report |
| Parallel lane | `pytest -n 4 -m "not destructive"` | No Make target; pytest-xdist |
| Destructive lane | `pytest -m destructive` | No Make target; serial, run after the parallel lane |
| Operations suite | `e2e/.venv/bin/python tools/devenv/agora_env.py e2e --with-overlays <env> tests/e2e/step_definitions -m ops` | Serial, alone on a compose environment; needs the services listed under "Operations suite" |

`destructive` scenarios need an idle stack and must never run in parallel (1 file today, `admin/payout_queue.feature`).
The commands of this table need `AGORA_ENV` (see below), apart from `make collect`. Headed mode: `AGORA_ENV=main HEADLESS=false make smoke`.

What a scenario may check and how it gets its data: `AGENTS.md`, "Shape of a scenario".

## Configuration

`config/settings.py` is the single source. Load order (first value wins, shell included):
shell env, then `.env`, then `env/.env.<ENV>` (`ENV` defaults to `local`). Only `env/.env.staging` is
committed; `.env` and `env/.env.local` are gitignored and optional. A key in `.env` wins over the same key
in `env/.env.<ENV>`; use the shell variable to override both. There is no `.env.example` and no drift gate.

| Variable | Default | Purpose |
|---|---|---|
| `ENV` | `local` | Selects `env/.env.<ENV>` |
| `AGORA_ENV` | none | Name of the environment under test; `agora_env.py e2e` sets it. Without it pytest stops, so a run never hits another stack by accident. `AGORA_ENV=main` tests the plain compose stack on its default ports, also for the Make targets |
| `BASE_URL` | `http://localhost:3000` | Frontend |
| `SELLER_BASE_URL` | `http://localhost:3001` | Seller app (`seller`); seller page objects set `app = "seller"` and `tests/e2e/support/apps.py` routes `/seller*` and `/sell` here |
| `ADMIN_BASE_URL` | `http://localhost:3002` | Admin app (`admin`); admin page objects set `base_url_setting = "admin_base_url"` |
| `SHIPPING_BASE_URL` | `http://localhost:3004` | Shipping app (`shipping`); `sign_in_shipping_app` puts the `shipping_session` cookie there |
| `GATEWAY_URL` | `http://localhost:8080` | Gateway |
| `HEADLESS` | `true` | Browser mode |
| `DEBUG` | `false` | Debug logging |
| `DEVICE` | unset | Playwright device emulation, e.g. `iPhone 12` |
| `SEED_PASSWORD` | `pass123` | Password of seeded accounts (`seed-marketplace.sh` uses `pass123`) |
| `KAFKA_BROKERS` | `localhost:9092` | Broker for the consumers. Compose publishes it on `localhost:19092`, so set that against plain compose; `agora_env.py e2e` sets it |
| `KAFKA_ORDER_TOPIC` | `order.events` | Order-fact assertions |
| `SEED_ADMIN_EMAIL`, `SEED_ADMIN_PASSWORD` | the local admin of `test-data` | Admin login. A deployed environment has its own password |
| `SSL_CERT_FILE` | unset | CA that signed the certificate of an https environment |
| `RECOMMENDATIONS_TRAINED` and the time windows | see `compose/README.md`, "What the tests have to be told" | Facts of the environment that a test cannot read |
| `FLIPT_URL` | `http://localhost:8083` | Flag toggling |
| `GATEWAY_CONTAINER` | `agora-gateway-1` | Its log is read by the legal pages scenarios |
| `NOTIFICATION_CONTAINER` | `agora-notification-1` | Its log is read by the account email scenarios |
| `STACK_NETWORK` | `agora_default` | Docker network for one-off containers (grpcurl, ghz) |

The timeout fields on `Settings` (`action_timeout_ms`, `navigation_timeout_ms`,
`expect_timeout_ms`) are not read from the environment by `get_settings()`.

## Run locally

Bring up the app under test from the repo root; `compose.yaml` includes the infra and every
service. An isolated stack per change comes from `tools/devenv/agora_env.py` (see
`docs/agents/project.md`). Every `agora_env.py` environment runs `compose/standing.yaml`, the always-on
e2e settings; add it as a second `-f` to run the suite against plain compose. The
shopping assistant builds its cards from `search` with and without it.

```bash
docker compose up -d --build                                         # infra + services
tools/seed/seed-marketplace.sh                              # seed accounts + catalog; the script approves the KYC and the listings as admin (ADMIN_EMAIL/ADMIN_PASSWORD)
```

Then:

```bash
cd e2e
make install        # uv sync --frozen --all-extras + Playwright Chromium
make collect
AGORA_ENV=main make smoke
```

The stack must be up for anything but `make collect`. Select an environment with `ENV`
(`AGORA_ENV=staging ENV=staging pytest -m smoke`).

### Operations suite

    e2e/.venv/bin/python tools/devenv/agora_env.py e2e --with-overlays <env> tests/e2e/step_definitions -m ops

It runs `agora_env.py e2e --with-overlays <env> tests/e2e/step_definitions -m ops`: one scenario at a time. Langfuse and the overlays
(`compose/README.md`) come up for the run and go away afterwards. It needs the docker CLI on the host, nobody else on the environment, and `prometheus`, `otel-collector`
(with `OTEL_ENABLED=true` for the gateway), `grafana` and an `eval` that migrated its database. Each scenario restores what it changed.

### Release to dev and promotion to staging

A release to `dev` and a promotion to `staging` run their e2e through `tools/devenv/release_e2e.py`, called by `tools/devenv/deploy.py`, over
the public https hosts. It runs the scenarios of the released units (`docs/FEATURE_MANIFEST.md`, "`services` chooses
the scenarios of a release") and repeats the failed ones once. If they stay red, `dev` keeps the release and `staging` goes back to the last healthy one.

`not-on-the-cluster.yaml` lists the scenarios that never run there, each with its reason. A scenario that names a
service that does not run in the environment is left out too. The run prints every scenario it leaves out.

### Standing settings (`compose/standing.yaml`)

The suite waits out timers that last minutes to days with the code defaults. `compose/standing.yaml`
shortens them, and it points the services at the fakes the tests control:

- `listing`, `order`: 20s reservation TTL, 2s sweep, short payment, return and shipping deadlines.
  Only uncommitted holds expire that fast; placed orders are committed and immune to the sweep.
- `order`: `RETURN_WINDOW=20s`, so the returns of a completed sale end, and its money can be paid out, in seconds.
- `search-indexer`: 30s tombstone TTL, 2s purge interval.
- `ai`: the `llm-fake` provider, a 200 ms recommendation budget.
- `search` and its indexer: `modelserve` in front of `tei-fake`.

Scenarios that depend on a setting fail fast and name the file when it is missing. By hand, from the
workspace root (add `-p <project>` for another project):

```bash
docker compose -f compose.yaml -f e2e/compose/standing.yaml up -d --build
docker compose -f compose.yaml -f e2e/compose/standing.yaml config | grep RESERVATION   # check
```

On the cluster, `dev` and `staging` have short windows too: `infra/gitops/envs/<env>/services/<unit>.yaml` sets them for
`identity`, `listing`, `order`, `payment`, `referral` and `search`. The other files in `compose/` serve one scenario
group each or conflict with a standing value; `compose/README.md` lists them.

Metrics and trace scenarios need the `observability` profile (`--profile observability`, or name the
services: `up -d prometheus otel-collector`) and `OTEL_ENABLED=true` in the shell that starts the stack: without it
the gateway exports nothing.

## Build, test, lint

| Command | Does |
|---|---|
| `make format` | `black .` |
| `make clean` | removes `test-results`, caches |

Ruff and black use line length 100, Python 3.10+. The gate is
`make check`, `make collect` and `make features-check`.

## Spec and verification

- `e2e` has no `FEATURES.yaml` of its own. Each owning unit ships
  `<unit>/FEATURES.yaml` (27 today); `scripts/features.py` reads them through `units.yaml`, validates
  against `schemas/features.schema.json`, checks that each `covered_by`
  (`<path under tests/e2e/features>::<Scenario name>`) resolves to a real scenario, and prints
  coverage. Convention and schema: `docs/FEATURE_MANIFEST.md`.
- `make features` reports; `make features-check` fails on any manifest or coverage error.
- `make spec-check CHANGE=<id>` runs `features-check` plus `scripts/spec_sync.py`: every
  `#### Scenario:` in `openspec/changes/<id>/specs/**/spec.md` must match an `automated`
  feature whose `covered_by` scenario exists (name match is normalized, substring either way).
  This is the archive gate in the root `AGENTS.md`. A scenario that cannot be produced end to
  end is exempt only if its spec body has a `**VERIFIED BY**: <unit test>` line and its
  FEATURES entry is `status: not-testable`; the reason goes in the change's `design.md`.
- Changes go through OpenSpec (`openspec/changes/<id>`) per the root README's ASDLC. The
  `spec-to-e2e` skill scaffolds feature, steps and page objects and flips the status to
  `automated`.

## How a feature adds an E2E test

1. Write a `.feature` under `tests/e2e/features/<area>/` with tags (`@smoke`, a persona,
   seeding tags like `@needsSeller` / `@needsListing`). Name the Scenario after the spec scenario.
2. Add steps in `tests/e2e/step_definitions/<area>_steps.py`; reuse `common_steps.py` first.
   Page objects never assert.
3. Bind them in `tests/e2e/step_definitions/test_<area>.py`: `scenarios("<area>/<file>.feature")`
   (relative to `bdd_features_base_dir = tests/e2e/features`) plus
   `from .<area>_steps import *`.
4. New page: `src/pages/<name>_page.py`, export in `src/pages/__init__.py`, register in
   `src/core/page_factory.py`.
5. Heavy precondition: add a row to `config/tags.py` (`TAG_PAYLOAD_MAP`) and tag the scenario;
   `seed_by_tags` seeds it via the gateway before steps.
6. New tag: register it in `pyproject.toml` `markers`.

## Layout

```
config/     settings, browser/device options, TAG_PAYLOAD_MAP
src/core/   BasePage, BaseComponent, PageFactory, ServiceFactory
src/pages/  page objects (+ components/)
src/api/    gateway service clients (seeding + hybrid auth)
src/constants/, src/models/  endpoints, routes, page names, timeouts; User and Listing
src/utils/  TestDataManager, faker(vi_VN), logger
tests/      conftest (fixtures/hooks/seeding), e2e/{features,step_definitions,flows,support}
unit/       tests of the fakes and helpers, no stack needed
fakes/      llm_fake, tei_fake (compose/README.md)
compose/    standing.yaml and the scenario overlays
scripts/    features.py + spec_sync.py (coverage gates)
schemas/    features.schema.json
test-data/  account and listing fixtures
env/        .env.staging (committed), .env.local (gitignored)
```

## Gotchas

- **Shops**: every helper that registers a seller opens a shop for it through `open_shop`
  (`src/api/services/shop_service.py`); pass `shop=False` only for a scenario about a seller
  without a shop.

- **Hydration**: server-rendered controls are visible and enabled before React attaches
  handlers, and an early click is silently dropped. Use
  `BasePage.wait_until_interactive(locator)` (`src/core/base_page.py`): it re-resolves the
  locator and polls until the element carries React's `__reactProps$` key. Used by the login,
  register, addresses and seller listing pages and several step files. Never replace it with a
  sleep.
- **Streamed pages**: Next streams Suspense content into hidden `div[id^="S:"]` nodes and
  swaps them in later, so a locator can match the fallback or the hidden copy. Every page
  object navigation goes through `BasePage.goto(url)` (`navigate()` calls it), which waits for
  `wait_streamed` once after the load, for buyer, seller and admin pages alike. A step that
  navigates without a page object calls `goto_streamed(page, url)` from the same module, which
  is the function `BasePage.goto` uses; steps should not call `page.goto` then read the page (many older
  step files still do).
  `LoginPage.login` waits for `wait_streamed` before filling, so it is safe after any redirect
  to `/login`. A page object action that triggers a server redirect (e.g.
  `AdminUsersPage.submit_status`) waits for it itself.
- `--strict-markers`: unregistered tags error out.
- `login_via_api` puts the raw gateway JWT in the `session`, `seller_session` and `admin_session` cookies
  of the buyer, seller and admin apps, and `sign_in_shipping_app` the `shipping_session` cookie; if a frontend wraps it, switch the default to UI login.
- `docker run` / `docker stop` scenarios need the docker CLI and the stack on
  `agora_default`; those that stop a service are in the operations suite.

## Known gaps

- `AGENTS.md` rule 2 forbids `wait_for_timeout`, but it is used in
  `BasePage.wait_until_interactive` (100 ms poll) and in 16 files
  (`grep -rl wait_for_timeout tests`).
- No Make targets for the parallel, destructive or operations lanes; `make test` runs
  everything but the operations suite serially, destructive included.
- No `.env.example` drift gate.
- Timeouts are not env-configurable (see Configuration).

## Links

Rules: root `AGENTS.md` and `e2e/AGENTS.md` (locator priority, reuse-first, no
assertions in page objects). ADRs: `docs/adr/`, notably 0009
(payment-order event integration).
