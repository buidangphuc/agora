# AGENTS.md — e2e

Working guide for this Python E2E platform. Read before adding or changing tests.
Architecture is ported from `bds-qa-e2e-web`; this file is the local contract.

## Architecture boundaries (do not cross)

- `tests/e2e/features/**.feature` — Gherkin only. No Python, no logic.
- `tests/e2e/step_definitions/` — Cucumber bindings + **assertions live here**.
  Shared/generic steps in `common_steps.py`; domain steps per area.
- `tests/e2e/flows/` — reusable API+UI orchestration (login, seeding). Extract here
  when logic is used by ≥2 step files.
- `tests/e2e/support/` — `world.py` (World), `state.py` (ScenarioState).
- `tests/conftest.py` — fixtures, bdd hooks, tag-scoped seeding.
- `src/core/` — `BasePage`, `BaseComponent`, `PageFactory`, `ServiceFactory`.
- `src/pages/` — locators + actions only. **No business assertions in page objects.**
- `src/api/` — gateway service clients (`*_service.py` extending `BaseService`).
- `config/`, `src/constants/`, `src/utils/`, `test-data/`.

## Hard rules

1. **Locator priority**: `get_by_role` → `get_by_label` → `get_by_placeholder` →
   `get_by_text` → `get_by_test_id` → CSS `locator` (last resort). No XPath.
   Many controls carry a `data-testid`, but role, label, `#id` and VN text still come first.
2. **No fixed sleeps** — never `page.wait_for_timeout()`. Use `expect(...)`,
   `wait_for_url`, `wait_for_load_state`, locator auto-waiting.
3. **No assertions in page objects/components** — only in step definitions.
4. **Barrel imports**: import from `src.pages`, `src.constants`, `src.utils`,
   `src.api.services`. New page/component/service must be added to its `__init__.py`
   (and pages also to `PageFactory`).
5. **Reuse-first**: check `common_steps.py` before adding a step. Promote a step to
   `common_steps.py` when used by ≥2 features.
6. Page methods return values or `None`; steps take the `world` fixture, log via
   `world.logger`, and share data through `world.state`.

## Two suites

- **e2e** (the default): runs after a deploy, over the public hosts. It never stops, recreates or reconfigures a service.
- **Operations suite** (`features/ops`, marker `ops`): stops or recreates a service, turns a switch of the whole environment, empties
  tables, or reads Prometheus, Grafana or Langfuse. It runs on request, alone, on a compose environment:
  `e2e/.venv/bin/python tools/devenv/agora_env.py e2e --with-overlays <env> tests/e2e/step_definitions -m ops`. pytest leaves it out unless `-m` selects it by `ops`, also when you name its file.
- A new scenario goes to the operations suite only when a lower test cannot prove it. Put it in `features/ops` with `@ops` on the
  Feature line, and restore in teardown what it changes.

## What belongs in e2e

- A scenario runs against a deployed environment, over its public hosts: the three apps and the gateway.
- No docker, SQL, Kafka, container name or direct service port in a scenario or its helpers (the operations suite is the exception).
- What proves the behaviour of one unit goes to a lower test: unit, component, store, contract or app wiring.
  e2e keeps what needs several deployed units or a real browser.
- Older scenarios that still break this are kept only until they are rewritten; do not copy them.

## Shape of a scenario

- Do one action and check that the expected kind of result arrives: a response, a row, a card, a page, a new state.
  Do not check what it contains. Titles, texts, ranking values, fixed ids and counts of environment data change.
- The scenario makes its own data through the real flow: register, become a seller, post a listing, view, add to
  cart, buy. It never writes to Postgres, Redis, Qdrant, OpenSearch or Kafka, and runs no seed script, to set up.
- Nothing is skipped because data is missing. Where the product specifies an outcome without the data (no trained
  model: no recommendations row), that outcome passes too.
- Behaviour rules stay asserted: permission, money, stock, state changes, delivery at least once, erasure.
- A scenario that walks the real flow and still fails may have found a defect: report it, do not soften it.

## Tags → markers

Gherkin tags become pytest markers (register new ones in `pyproject.toml`).
- `@smoke` critical path · `@buyer` / `@seller` / `@auth` persona
- `@needsSeller` / `@needsBuyer` seed an account · `@needsListing` seed a listing
  (payload in `config/tags.py::TAG_PAYLOAD_MAP`). Seeding runs via `seed_by_tags`
  before steps — never seed heavy data inside `@smoke`.

- `@overlay_<name>` needs `compose/<name>.override.yaml`; only the operations suite uses one, and its
  command brings it up (`compose/README.md`).

## Validate before a PR

```bash
make check       # ruff + black --check
make collect     # pytest --collect-only (feature<->step wiring)
make buyer / make seller / make auth   # affected suites (stack must be up)
```

## Hybrid auth

`tests/e2e/flows/auth_flow.py::login_via_api` logs in via the gateway and injects
the JWT as the `session`, `seller_session` and `admin_session` cookies of the three
apps (fast path). `login_via_ui` drives the real form (used only to test login
itself). The cookie value **is** the raw gateway JWT — if a frontend ever wraps it,
switch the default to UI login.
