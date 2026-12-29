# Feature Manifest — convention & schema

> Status: **adopted**. Every unit with features has a `FEATURES.yaml`; `scripts/features.py` (`make features-check`) validates
> them. The `spec-to-e2e` skill (`.claude/skills/spec-to-e2e/SKILL.md`) writes the entries and the tests.

## Why

Every unit already has a `README.md`, but those are **repo-understanding** docs —
organized by technical layer (RPC catalog, DB schema, route list). They answer
"what is this service?" They do **not** give an automation agent a clean,
feature-by-feature contract it can turn into a test.

To write that test, the agent needs, per feature: who
the actor is, where the journey starts, which RPCs/preconditions set it up, the key
selectors, and acceptance criteria already phrased as Given/When/Then. That is what
this manifest captures.

The manifest **does not replace the README** — it adds a thin, structured,
feature-centric layer next to it.

## The convention

- **One file per unit**: `<unit>/FEATURES.yaml`, owned by that unit's team, so it
  stays in sync with the code (unlike a central file that drifts).
- **e2e aggregates** the `FEATURES.yaml` of every unit in `units.yaml`, validates each against
  [`schemas/features.schema.json`](../schemas/features.schema.json) (`scripts/features.py`).
- A feature is owned by the unit that **owns the capability**, even when the UI
  lives in `buyer` (e.g. `order.purchase-saga` → `order`). `services:`
  lists the units whose behaviour the scenario checks (next section). Purely presentational UI → `buyer`.

## `services` chooses the scenarios of a release

`tools/devenv/release_scenarios.py` runs a scenario for a release when an `automated` entry that covers it
sits in a released unit or names one under `services`. Several entries can cover one scenario; their units
add up. A release of `gateway` runs every scenario, and the `@smoke` scenarios run for every release. The
operations suite runs for none.

- List a unit when a When step acts through it, or a Then step depends on its result.
- Leave out a unit that only prepares: register, sign in, become a seller, seed a listing, an address or a
  paid order as a Given. The `@smoke` scenarios cover those paths.
- The unit that holds the entry always counts, listed or not.
- An entry of an app (`buyer`, `seller`, `admin`) with `covered_by` names at least one backend unit besides
  `gateway`. If its scenario checks no backend, it sets `no_backend: true` instead.

Example: a buyer cancels an order that was paid as a Given, and the refund is read from the payment. The
entry lists `order` and `payment`, not `identity` and `listing`.

`scripts/features.py` prints the number of scenarios per release.

## Field reference (summary — schema is authoritative)

| Field | Purpose |
|---|---|
| `id` | Stable `<domain>.<slug>` key; coverage traceability across the units. |
| `persona` | Which account the scenario logs in as (`preconditions.login` may override). |
| `priority` | `P0` → eligible for `@smoke`. |
| `entry_route` | Where the scenario navigates first (`{param}` allowed). |
| `services` | The units whose behaviour the scenario checks. They choose the releases that run it (see above). |
| `no_backend` | `true` on an app entry whose scenario checks no backend, e.g. a static page. Not allowed beside a backend unit under `services`. |
| `preconditions.login` / `.seed_tag` | Login persona + a `TAG_PAYLOAD_MAP` marker that seeds state via the gateway API. |
| `api.seed` / `.exercised` | RPCs (`<service>.v1.<Method>`) for setup and for coverage/API assertions. |
| `ui.key_elements` | `name → semantic-locator` (our `role:`/`label:`/`text:`… DSL) → seeds page objects. |
| `acceptance` | Gherkin-ready lines → become the Scenario body. |
| `tags` | Become pytest markers. |
| `status` | `planned` (no test yet) · `automated` · `manual` · `not-testable` (no e2e; name the proving test under `tests`). |
| `covered_by` | Set to `<path under tests/e2e/features>::<Scenario>` once automated → closes the loop. |
| `tests` | Lower-level evidence: repo-root-relative test paths under `unit`, `contract`, `property`, `integration` or `leakage`. |
| `kind` | Scenario kind (default `user_behaviour`); sets the evidence that `features.py --test-levels` expects. |

## Authoring gotcha

Inside a YAML flow list, quote any path containing `{param}` — `{` starts a flow
mapping otherwise: `related_routes: ["/checkout/pay/{order_id}", /cart]`.
Plain scalars (`entry_route: /listing/{listing_id}`) are fine unquoted.
