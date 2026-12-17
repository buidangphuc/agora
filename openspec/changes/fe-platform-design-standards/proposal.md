## Why

`fe-platform` enforces how a screen looks (tokens, catalog, a11y) and which package may import which, but nothing says how the code inside a feature is layered, how a frontend design is written before code, or how a multi-step client flow tracks its state. Each new screen therefore invents its own shape, and a bug in a flow is debugged by reading booleans spread over components. A review of `bds-fe-portal` (its Sellernet design template, ADR discipline and the `CreateFlowV2` stepper) showed patterns worth adopting; this change brings them in as rules a command checks.

## What Changes

- A frontend `design.md` template (`fe-platform/docs/design-template.md`): hard constraints, a state ownership table, TypeScript contracts, an error matrix (400, 409, 5xx, timeout, double submit), file impact and testable invariants that each name their test. `openspec/config.yaml` gets design rules that point frontend changes at it.
- An ADR template (`docs/ADR/0000-template.md`) with Concern, Hard Constraints and Verification sections, and ADR-0007 recording the layering and stepper decisions.
- Guideline additions in `docs/agents/frontend.md`: feature layers (page, view, domain), one status union instead of boolean flags, late async results are dropped, a screenshot is not a requirement, test rules.
- Two new rules in `scripts/check-boundaries.mjs`: a `*View.tsx` file imports only presentation code, and a `domain/` file imports no framework or loader code.
- A headless multi-step engine in `@fe-platform/ui`: `useStepperEngine` on a pure `stepperReducer`, with one status union, per-step validation, ordered navigation that cannot skip an unvalidated step, cancellation of late async work and a submit lock. Minor bump, vendored into the three apps.
- `templates/app` follows the new layers: pure mappers and labels move from `lib/` to `domain/` (and stop importing the server-only products loader), and the reference pages render through `*View.tsx` files.
- No change to the code of `team-frontend`, `team-frontend-seller` or `team-frontend-admin` beyond their vendored tarballs; applying the layer rules there is a separate change.

## Capabilities

### New Capabilities
none (developer-facing conventions and a headless hook; no product behaviour)

### Modified Capabilities
none

`skip_specs: true` is set in `.openspec.yaml`.

## Impact

- `fe-platform/docs/`, `fe-platform/scripts/check-boundaries.mjs` and its tests, `fe-platform/packages/ui` (two new files, exports, catalog, changeset), `fe-platform/templates/app` (file moves and view extraction), root `openspec/config.yaml`.
- The three apps' `vendor/fe-platform-ui.tgz` and lockfiles change because the tarball content changes.
- `npm run check` gains two boundary rules; no new command.

## Non-goals

A form library, a visual wizard component beyond the existing `Stepper`, a template screen that uses the engine, URL-driven step state (the buyer checkout keeps its server-rendered `?step=` model), a money class (the backend owns totals), file renames to kebab-case, and any refactor of the three apps.

## Non-functional requirements

- `npm run check` stays under 60 s locally.
- The engine has no dependency beyond React and adds no runtime dependency to `@fe-platform/ui`.
- The reducer is pure and covered without rendering; the hook is covered in jsdom.

## Data classification

| Data element | Class | Retention | Controls |
|---|---|---|---|
| Step ids, status, field error messages held in hook state | internal | component lifetime | never logged or persisted by the engine |

The engine stores no form values; the caller owns them. No personal data handled.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Submit action (order, payment) | Double submit from a double click or Enter | ref lock taken before the first await; second call returns false |
| Step gating | Jumping to a later step without validating earlier ones | `goTo` refuses a step with an unvalidated predecessor |
| UI state | A late validation response overwrites a newer state | generation token and `AbortController`; stale results are dropped |
