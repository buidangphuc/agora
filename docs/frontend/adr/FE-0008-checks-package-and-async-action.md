# FE-0008: A vendored checks package and one async-action hook for the apps

Status: accepted, 2026-12-16. Amended by FE-0009: the checks package is a workspace package, not vendored.

Concern: tooling, state

Change: `openspec/changes/archive/2026-12-17-frontend-apps-layer-standards`

## Context

FE-0007 put the layer rules in `packages/web/scripts/check-boundaries.mjs`, which the three apps cannot run: each app builds from its own directory (FE-0006). The apps tracked in-flight work with boolean flags and five copies of a pending hook, two of them without a lock against a second call.

## Decision

- The boundary checker SHALL live in `@fe-platform/checks` with a `fe-checks` binary and be vendored into every app as a dev dependency. `packages/web` SHALL run its own check through the same package.
- The view rule SHALL treat `@/components/*`, a component of the same feature and `@/features/<name>/<Component>` as presentation, and SHALL deny server actions (`actions`, `*Actions`), `use*` hook modules, `lib/` and `generated/` in a `*View.tsx` file.
- In-flight state SHALL be `useAsyncAction` from `@fe-platform/ui` (or `useStepperEngine` for a multi-step flow). A boolean `useState` named like an in-flight flag SHALL fail the check (`async-boolean-state`). Visibility toggles stay booleans.

## Alternatives considered

- **Copy the script into each app, as `check-tokens.mjs` is:** rejected by the owner; three copies drift.
- **Keep `usePending` per app:** rejected; the copies already disagree on locking.
- **Detect in-flight flags by data flow instead of by name:** rejected as far more code for the same catch; a new name is added to the pattern with a test.

## Hard constraints

- `@fe-platform/checks` has no build step and one peer dependency, `typescript`, which every consumer already has. It reads imports with the TypeScript parser, never with regular expressions: a hand-written scanner missed comments, regex literals and same-line imports (PR 135 review).
- `useAsyncAction` takes its lock before the first await and never stores a backend message; a thrown task yields the fixed code `unexpected`.
- An app's `npm run check` runs `fe-checks boundaries`.

## Verification

- `packages/web/checks/src/boundaries.test.mjs`, `packages/web/scripts/checks.test.mjs`, `packages/web/ui/src/useAsyncAction.test.tsx`.
- `npm run vendor:check` (five tarballs) and each app's `npm run check`.

## Consequences

- One source for the rules; a rule change reaches the apps through `npm run vendor`.
- A fifth vendored package to version.
- Reopen if a shared authenticated registry replaces vendoring (FE-0004); then the apps depend on the published package instead.
