## Why

`fe-platform-design-standards` gave the platform layer rules, a design template and a headless stepper, but the three apps (`team-frontend`, `team-frontend-seller`, `team-frontend-admin`) run none of it: their `npm run check` has no boundary rule, 22 files named `*View.tsx` import server actions, analytics, proto types and data hooks, pure helpers sit beside components, and async state is tracked by about 25 ad-hoc booleans plus five copies of a pending hook with two different behaviours (one has no double-submit lock). The standard only helps debugging once the old code follows it.

## What Changes

- A new published package `@fe-platform/checks` holding the boundary checker with a `fe-checks` binary, vendored as a fifth tarball; `fe-platform` runs its own check through it, and each app adds it to `npm run check`.
- The view rule learns the apps' layout: `@/components/*`, another feature's component and a same-directory component are presentation; server actions (`actions`, `*Actions`), `@/lib/*`, `@/generated/*` and hooks that load data are not.
- A new rule `async-boolean-state`: a boolean `useState` named like an in-flight flag (`pending`, `loading`, `submitting`, `saving`, `sending`, `uploading`, `busy`, ...) is a violation; visibility toggles (`open`, `collapsed`, ...) stay booleans.
- `useAsyncAction` in `@fe-platform/ui`: one status union (`idle`, `running`, `error`) with a ref lock. It replaces `usePending` and `usePendingAction` (five copies) and the ad-hoc flags.
- In the three apps: every `*View.tsx` renders from props (a container beside it owns actions, analytics and state, or the file is renamed when it is a container); pure helpers move to `features/<name>/domain/`; async booleans move to `useAsyncAction`, or to `useStepperEngine` where a component walks steps.
- No behaviour, copy, route, `data-testid`, role or accessible name changes. No backend or proto change.

## Capabilities

### New Capabilities
none (internal structure; no product behaviour)

### Modified Capabilities
none

`skip_specs: true` is set in `.openspec.yaml`. No `FEATURES.yaml` entry changes; the existing e2e scenarios are the regression net.

## Impact

- `fe-platform`: new `packages/checks`, `scripts/check-boundaries.mjs` becomes a thin caller, `scripts/vendor.mjs` packs five tarballs, `packages/ui` gains `useAsyncAction` (minor), ADR-0007 gains the app rules, catalog and changesets.
- The three apps: `package.json`, lockfile, `vendor/`, Dockerfile unchanged in shape (`COPY vendor` already there), and roughly 20 view files, 46 pure helper files moved (23, 15 and 8), about 25 components with async flags, five hook files deleted, importers and tests updated.
- `npm run check` in each app gains the boundary step.

## Non-goals

Changing the buyer checkout's URL-driven steps, moving components into `@fe-platform/ui`, converting visibility toggles, renaming files to kebab-case, introducing a form library, restyling, and touching `team-ai` or any backend.

## Non-functional requirements

- Each app's `npm run check` stays under 90 s locally.
- No added client JavaScript beyond `useAsyncAction` (smaller than the five hooks it replaces); First Load JS of each app's main routes does not grow by more than 1 kB.
- Every refactored component keeps its existing unit tests passing with assertions unchanged, except imports and hook mocks.

## Data classification

| Data element | Class | Retention | Controls |
|---|---|---|---|
| Action status and error code in hook state | internal | component lifetime | never logged; no backend message or personal data stored |

No personal data handled.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Mutating actions (order, payout, moderation) | A refactor drops a double-submit guard | `useAsyncAction` takes its lock before the first await; INV-3 test; existing guard tests kept |
| Server actions | A view reaching an action directly bypasses the container's guard or tracking | rule `view-imports-data` fails the app check |
| Behaviour parity | A moved helper or split component changes output | unit tests unchanged, per-app build, e2e suites for buyer, seller and admin |
