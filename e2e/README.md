# e2e

Python end-to-end test **platform** for the marketplace monorepo, built on **pytest-bdd +
Playwright** (sync API). It is a test runner, not a service: it owns no database, serves no
RPCs and publishes no events. It is not deployed. It runs on the host. Feature teams plug in scenarios; the platform also hosts
the repo-wide coverage gates (`FEATURES.yaml`, `spec-check`).

Design is ported from the `bds-qa-e2e-web` Cucumber+Playwright suite: Page Object Model, a
per-scenario World, page/service factories, tag-driven API seeding and env-based config.

## What it drives (contract)

- **UI**: `buyer` (Next.js, `BASE_URL`, default `http://localhost:3000`) `seller` (`SELLER_BASE_URL`, default `http://localhost:3001`) and `admin` (`ADMIN_BASE_URL`, default `http://localhost:3002`).
- **API (seeding, hybrid auth, probes)**: `gateway` Connect/JSON (`GATEWAY_URL`, default
  `http://localhost:8080`). Endpoint paths are in `src/constants/gateway_endpoints.py`; clients
  are in `src/api/`. The gateway enforces authorization; the tests only probe it (for example
  cross-user access checks).
- **Kafka** (`confluent-kafka`): consumers of `analytics.events` (tracking envelopes
  produced by the gateway) and `order.events` (`order` outbox facts); flows:
  `tests/e2e/flows/tracking_flow.py`. Some scenarios also read
  `identity.events`, `listing.events`, `engagement.events` and `referral.events`, and several
  produce records themselves (for example `UserErased` in `tests/e2e/support/erasure_events_support.py`).
- **Flipt** (`FLIPT_URL`): toggles flags per scenario (`flipt_flow.py`), notably
  `checkout-enabled`.
- **Docker CLI** on the host: fault injection and the recsys job (see below).

Data: none (test accounts and listings are created through the gateway; fixtures are in `test-data/`).

## Test lanes

Markers are registered in `pyproject.toml` (`--strict-markers`: an unregistered tag
fails collection). Select with `pytest -m <marker>`.

| Lane | Command | Notes |
|---|---|---|
| Wiring check | `make collect` | `pytest --collect-only`, no browser, no stack needed |
| Smoke | `make smoke` | `@smoke`, headless, JUnit + self-contained HTML report in `test-results/` |
| Personas | `make buyer`, `make seller`, `make auth`, `make wap` | `wap` = smoke with `DEVICE='iPhone 12'` |
| Full, serial | `make test` | Everything, including `destructive`, one worker, with report |
| Parallel lane | `pytest -n 4 -m "not destructive"` | No Make target; pytest-xdist |
| Destructive lane | `pytest -m destructive` | No Make target; serial, run after the parallel lane |
| With overlays | `tools/devenv/agora_env.py e2e --with-overlays <env> tests/e2e` | Brings up the overlay of every `@overlay_<name>` scenario, then restores the services (`compose/README.md`) |

`destructive` scenarios stop a real stack service, flip a stack-wide switch
(`checkout-enabled`) or need an idle stack; they restore state in teardown and must never run in parallel. List the files that hold them with
`grep -rl "@destructive" tests/e2e/features` (18 today).
The commands of this table need `AGORA_ENV` (see below), apart from `make collect`. Headed mode: `AGORA_ENV=main HEADLESS=false make smoke`.

Run files in parallel with `pytest -n`, not as separate pytest processes: the recsys and featurestore jobs isolate
their Redis DB (`10+N`) and Qdrant collections by xdist worker, and processes without a worker id all use DB 10.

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
| `GATEWAY_URL` | `http://localhost:8080` | Gateway |
| `HEADLESS` | `true` | Browser mode |
| `DEBUG` | `false` | Debug logging |
| `DEVICE` | unset | Playwright device emulation, e.g. `iPhone 12` |
| `SEED_PASSWORD` | `pass123` | Password of seeded accounts (`seed-marketplace.sh` uses `pass123`) |
| `KAFKA_BROKERS` | `localhost:9092` | Broker for the consumers. Compose publishes it on `localhost:19092`, so set that against plain compose; `agora_env.py e2e` sets it |
| `KAFKA_ANALYTICS_TOPIC` | `analytics.events` | Tracking assertions |
| `KAFKA_ORDER_TOPIC` | `order.events` | Order-fact assertions |
| `FLIPT_URL` | `http://localhost:8083` | Flag toggling |
| `SEARCH_CONTAINER` | `agora-search-1` | Stopped by the assistant grounding scenario |
| `GATEWAY_CONTAINER` | `agora-gateway-1` | Restarted by session revocation |
| `NOTIFICATION_CONTAINER` | `agora-notification-1` | Restarted by notification hardening |
| `RECSYS_IMAGE` | `agora-recsys:local` | Image run by the recsys job scenarios |
| `STACK_NETWORK` | `agora_default` | Docker network for the job container |

The timeout fields on `Settings` (`action_timeout_ms`, `navigation_timeout_ms`,
`expect_timeout_ms`) are not read from the environment by `get_settings()`.
`scripts/upload_test_results.py` reads `DD_API_KEY` / `DATADOG_API_KEY` (stub).

## Run locally

Bring up the app under test from the repo root; `compose.yaml` includes the infra and every
service. An isolated stack per change comes from `tools/devenv/agora_env.py` (see
`docs/agents/project.md`). Every `agora_env.py` environment runs `compose/standing.yaml`, the always-on
e2e settings; add it as a second `-f` to run the suite against plain compose. The
shopping assistant builds its cards from `search` with and without it.

```bash
docker compose up -d --build                                         # infra + services
tools/seed/seed-marketplace.sh                              # seed accounts + catalog; the script approves the KYC and the listings as admin (ADMIN_USERNAME/ADMIN_PASSWORD)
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

### Fault-injection scenarios

`tests/e2e/flows/stack_flow.py` shells out to `docker stop` / `docker start` on the container
names in the table above (a genuine failure, no test hooks in production code) and waits for
recovery through the gateway. Run these only on an idle stack, serially, with the docker CLI
available on the host.

### Recsys job scenarios

The `@recsys` scenarios run the real
`recsys` batch job as a black box via `tests/e2e/flows/recsys_job_flow.py`: `docker run`
of `RECSYS_IMAGE` on `STACK_NETWORK`, with `recsys_job_driver.py` mounted as the program. The
driver writes the Parquet from the scenario events, runs `python -m recsys` and snapshots the
stores. The job refuses a run without an `item_attributes@v2` snapshot (exit 2), so the driver
writes one marking every dataset listing published unless the run sets `@item_attributes` (a dict
of statuses, or `null` for no snapshot). The `mlr` job driver gets the same default from `tests/e2e/flows/item_attributes_support.py`, copied next to it like `registry_support.py`. Live plans train at `RECS_VECTOR_DIM` (default 64), the
size ai serves; namespace plans keep rank 4. Prerequisites: the image must be built beforehand (the root compose service
`recsys`, profile `jobs`, tags it `agora-recsys:local`), and Redis and Qdrant must
be running on the network (hosts `redis`, `qdrant`). Isolation is per xdist worker: Redis DB
`10+N` and Qdrant collections `e2e_recsys_gwN_*`; live serving data (Redis DB 0, default
collections) is not touched.

### Standing settings (`compose/standing.yaml`)

The suite waits out timers that last minutes to days in a deployed environment. `compose/standing.yaml`
shortens them, and it points the services at the fakes the tests control:

- `listing`, `order`: 20s reservation TTL, 2s sweep, short payment, return and shipping deadlines.
  Only uncommitted holds expire that fast; placed orders are committed and immune to the sweep.
- `payment`: `PAYOUT_HOLD_WINDOW=20s`, so a sale's proceeds leave the payout hold in seconds.
- `search-indexer`: 30s tombstone TTL, 2s purge interval.
- `ai`: the `llm-fake` provider, a 200 ms recommendation budget.
- `search` and its indexer: `modelserve` in front of `tei-fake`.

Scenarios that depend on a setting fail fast and name the file when it is missing. By hand, from the
workspace root (add `-p <project>` for another project):

```bash
docker compose -f compose.yaml -f e2e/compose/standing.yaml up -d --build
docker compose -f compose.yaml -f e2e/compose/standing.yaml config | grep RESERVATION   # check
```

Deployed environments keep the code defaults. The other files in `compose/` serve one scenario group each
or conflict with a standing value; `compose/README.md` lists them.

Metrics and trace scenarios need the `observability` profile (`--profile observability`, or name the
services: `up -d prometheus otel-collector`) and `OTEL_ENABLED=true` in the shell that starts the stack: without it
the gateway exports nothing.

## Build, test, lint

| Command | Does |
|---|---|
| `make check` | `ruff check .` + `black --check .`, the pre-PR gate |
| `make format` | `black .` |
| `make collect` | feature-to-step wiring |
| `make features-check` | `scripts/features.py --strict`, the coverage gate |
| `make test-levels` | reports the minimum test evidence per feature kind; not a gate |
| `make clean` | removes `test-results`, caches |

Ruff and black use line length 100, Python 3.10+. There is no CI workflow in this repo; treat
`make check`, `make collect` and `make features-check` as the CI-equivalent gate.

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
compose/    standing.yaml, preview.yaml and the scenario overlays
scripts/    features.py + spec_sync.py (coverage gates); generate_report.py, upload_test_results.py
schemas/    features.schema.json
test-data/  account and listing fixtures
env/        .env.staging (committed), .env.local (gitignored)
```

## Gotchas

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
  of the three apps; if a frontend wraps it, switch the default to UI login.
- `docker run` / `docker stop` scenarios need the docker CLI and the stack on
  `agora_default`.

## Known gaps

- `AGENTS.md` rule 2 forbids `wait_for_timeout`, but it is used in
  `BasePage.wait_until_interactive` (100 ms poll) and in 25 step files
  (`grep -rl wait_for_timeout tests`).
- No Make targets for the parallel or destructive lanes; `make test` runs
  everything serially, destructive included.
- No CI workflow in this repo, and no `.env.example` drift gate.
- Timeouts are not env-configurable (see Configuration).
- `scripts/upload_test_results.py` is a stub.

## Links

Rules: root `AGENTS.md` and `e2e/AGENTS.md` (locator priority, reuse-first, no
assertions in page objects). ADRs: `docs/adr/`, notably 0009
(payment-order event integration).
