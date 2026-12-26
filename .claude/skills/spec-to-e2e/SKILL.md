---
name: spec-to-e2e
description: Turn an OpenSpec change into e2e coverage. Reads the change's spec scenarios, updates the owning repo's FEATURES.yaml, scaffolds the .feature + steps + page objects in e2e, runs them against the local stack, and flips the feature status to automated. Use after /opsx:propose (to plan e2e early) or during /opsx:apply (to build the e2e track), or whenever a change's user-facing scenarios need tests.
allowed-tools: Bash, Read, Edit, Write, Glob, Grep
license: MIT
compatibility: Requires the local marketplace stack running (frontend :3000, gateway :8080) and e2e set up.
metadata:
  author: e2e
  version: "1.0"
---

# spec-to-e2e — the e2e track of a spec-driven change

You are wiring an OpenSpec change into the **e2e** test platform so the
change's `#### Scenario:` blocks that need a running stack become runnable e2e tests. One
spec scenario ↔ one `FEATURES.yaml` entry; the entry points either to a `.feature` scenario
(`covered_by`) or to the lower-level test that proves it (`tests:`).

## Inputs
- A change id (else run `openspec list` / ask which change).
- Read its spec deltas: `openspec show <change-id>` (and the files under
  `openspec/changes/<change-id>/specs/<capability>/spec.md`).

## Ground rules (read these first)
- Conventions: `e2e/AGENTS.md` (locator priority, no fixed sleeps, no
  assertions in page objects, barrel imports, reuse-first steps).
- Manifest contract: `e2e/docs/FEATURE_MANIFEST.md`;
  schema `e2e/schemas/features.schema.json`.
- Ownership: a feature lives in the repo that OWNS the capability (frontend is the UI
  shell only).
- `services:` lists the units whose behaviour the scenario checks: a When step acts through it, or a Then
  step depends on its result. Leave out units that only prepare (sign in, seed a listing). The list chooses
  which releases run the scenario in `staging`, so a missing unit lets a broken release pass. An app entry
  names a backend unit besides `gateway`, or sets `no_backend: true`.

## Steps
1. **Map** each spec scenario to a feature: pick the owning repo, choose/append a
   `feature.id` (`<domain>.<slug>`) in `<repo>/FEATURES.yaml`, fill
   persona/entry_route/services/preconditions(seed_tag)/api/ui.key_elements, and put
   the scenario's WHEN/THEN into `acceptance` (Gherkin-ready). Set `status: planned`,
   `covered_by: null` for now.
   **Pick the level first.** Provable by a unit, component or integration test → `status:
   not-testable`, `tests: {unit|integration: "<path>::<test>"}`, a `**VERIFIED BY**:` line in
   the spec scenario, and no `.feature`. Keep e2e for the capability's main journey, effects
   across services and real browser behaviour.
2. **Scaffold** in e2e using the standard loop:
   - `.feature` under `tests/e2e/features/<area>/` (tags = markers; register any new
     marker in `pyproject.toml`).
   - Steps in a NEW `<area>_steps.py` (reuse `common_steps`:
     `the "<page>" page is open`, `I navigate to the "<page>" page`,
     `I am logged in as a buyer/seller via API`). Never edit another change's step file.
   - New page object → add to `src/pages/__init__.py` + `src/core/page_factory.py` +
     `src/constants/pages.py`. Assertions only in steps.
   - Binder `test_<area>.py`: `scenarios(...)` + `from ..._steps import *`.
   - Seeding: reuse tag hooks (`@needsSeller/@needsBuyer/@needsListing/@needsAddress/@needsOrder`).
3. **Run** against the live stack: `e2e/.venv/bin/python tools/devenv/agora_env.py e2e <env>
   tests/e2e/step_definitions/test_<area>.py`.
   Fix locators/timing (wait on real signals, never `wait_for_timeout`). If a
   scenario is blocked by a real backend gap, keep the entry `planned`/`manual` with a
   `notes: BLOCKED: ...` line and leave the scenario out of the `.feature` file: `features-check`
   refuses a scenario without an `automated` entry.
   A scenario that cannot run over the public hosts belongs in a lower test. A line in
   `e2e/not-on-the-cluster.yaml` is the last resort: it needs a reason that a run or the code proves.
4. **Flip** each green feature: `status: automated`,
   `covered_by: "<area>/<file>.feature::<Scenario name>"`.
5. **Gate**: `make -C e2e features-check` (must exit 0; it refuses a scenario without an owner entry, an
   app entry without a backend and a wrong line of `not-on-the-cluster.yaml`) and
   `ruff check . && black --check .`.

## Output
Report per scenario: automated (with covered_by) / blocked (with reason). The change
is ready when every scenario is `automated` and green, or names an existing lower test.
