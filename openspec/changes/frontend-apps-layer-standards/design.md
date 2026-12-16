## Context

Depends on `fe-platform-design-standards` (ADR-0007), stacked on its branch. Facts from the audit of `origin/main` on 2026-12-16:

- `*View.tsx` files: buyer 9, seller 2, admin 11. With the template rule they report 59 violations; about 20 are real (actions 7, `@/lib/*` 9, `@/generated/*` 5), the rest are same-directory components.
- Boolean state: about 90 `useState(true|false)`; 30 named `open` and other visibility flags; about 25 in-flight flags (`pending` 14, `loading` 4, `uploading` 2, plus single uses); the rest are outcome flags (`added`, `removed`, `submitted`, `failed`, `denied`).
- Pending hooks: `team-frontend/src/lib/usePending.ts`, `features/order/usePendingAction.ts`, `features/account/usePendingAction.ts`, `team-frontend-seller/src/features/seller/usePending.ts`, `team-frontend-admin/src/lib/usePending.ts`. `usePending` has no lock; `usePendingAction` has one.
- Pure helper files (`.ts`, no React, Next, `server-only`, gateway or session import) in `features/`: buyer 23 in 12 features, seller 15 in 4, admin 8 in 5.
- The apps build from their own directory and already vendor four tarballs (ADR-0006).

## Decisions

1. **`@fe-platform/checks`** (owner decision: a vendored package, not a copied script). Contents: `scanImports`, `scanState`, `scanTree`, the file walker and a `fe-checks` bin (`fe-checks boundaries [dir...]`, default `src`). Plain `.mjs`, no build step; `typescript` is its one peer dependency, because imports are read with the TypeScript parser (a regex scanner missed comments, regex literals and same-line imports in the PR 135 review). `fe-platform/scripts/check-boundaries.mjs` imports from it and keeps the `packages`/`templates` roots. `scripts/vendor.mjs` adds `fe-platform-checks.tgz`; apps add `"@fe-platform/checks": "file:./vendor/fe-platform-checks.tgz"` as a dev dependency and `fe-checks boundaries` to `check`.
2. **View allow-list for apps.** Added to the template list: `@/components/`, a relative import inside the same feature, and `@/features/<other>/<Component>`. Denied even when relative: a module whose basename is `actions` or ends in `Actions`, a `use*` hook module other than `@fe-platform/ui` hooks, `@/lib/`, `@/generated/`. `domain/` under a feature is allowed. Type-only imports stay allowed.
3. **Containers.** A `*View.tsx` that owns state or calls actions is split: `<Name>View.tsx` keeps the markup and takes callbacks and status as props; `<Name>.tsx` (the container, `"use client"` when it needs hooks) owns `useAsyncAction`, analytics and the action call. A file that is only a container is renamed without `View` when a split would leave an empty view. Proto enums in a view become plain view-model fields mapped in `domain/`.
4. **`domain/` per feature.** Pure helpers move to `features/<name>/domain/<file>.ts` with their tests; `@/lib` helpers a view needs (`apps`, `media`) that are pure move to `src/domain/`. Imports are rewritten; no re-export shims.
5. **`useAsyncAction`** in `packages/ui/src`:

   ```ts
   export type ActionStatus = "idle" | "running" | "error";
   export type AsyncAction = {
     status: ActionStatus; isRunning: boolean; error: string | null;
     run: <T>(task: () => Promise<T>) => Promise<{ ok: true; value: T } | { ok: false }>;
     reset: () => void;
   };
   export function useAsyncAction(): AsyncAction;
   ```
   A call while running resolves `{ ok: false }` without running the task. A thrown task sets `error` to the fixed code `"unexpected"` and status `error`; the caller maps codes to copy. Unmount stops state updates.
6. **Outcome flags** that pair with an in-flight flag (`added`, `removed`, `submitted`, `failed`) become one local union per component (for example `"idle" | "running" | "done" | "error"`), not a second boolean. A lone outcome flag with no async partner stays.
7. **Rule `async-boolean-state`.** `scanState(file, text)` flags `useState(true|false)` or `useState<boolean>` whose variable matches `/^(is)?(pending|loading|submitting|saving|sending|uploading|busy|searching|applying|removing|adding|fetching)$/i`. Test files exempt.
8. **Step components.** A component that walks steps on the client with its own index or flags moves to `useStepperEngine`. The buyer checkout keeps `?step=` (ADR-0007). The audit found no other client stepper; this decision records the rule, with zero expected call sites.
9. **Order of work.** Wave 0 (`fe-platform`, sequential): checks package, rules, `useAsyncAction`, vendor. Wave 1 (three apps in parallel, disjoint write sets): adopt the checker, then views, then `domain/`, then async state; each app's `npm run check` and build. Wave 2: e2e for buyer, seller and admin, one stack at a time.

## State & Data Flow

| Data / State | Owner | Type | Lifecycle / Invalidation |
|---|---|---|---|
| action status and error code | `useAsyncAction` in the container | Local | idle on mount; `running` during the call; `reset` or the next `run` clears an error |
| visibility (`open`, `collapsed`) | the component | Local | unchanged |
| view model | page or container, mapped in `domain/` | Server / Local | per render |

## Error Matrix (`useAsyncAction`)

| Case | Behaviour | State after |
|---|---|---|
| Task resolves | `{ ok: true, value }` | `idle` |
| Task throws | `{ ok: false }` | `error`, `error: "unexpected"` |
| Second `run` while running | `{ ok: false }`, task not called | unchanged |
| Task settles after unmount | result returned, no state update | n/a |

## Testable Invariants

- INV-1: every app's `npm run check` runs `fe-checks boundaries` and exits 0. Test: the three app checks.
- INV-2: a `*View.tsx` importing an action, `@/lib/*`, `@/generated/*` or a data hook fails; a same-feature component and `@/components/*` pass. Test: `packages/checks` tests.
- INV-3: `useAsyncAction.run` called twice runs the task once. Test: `packages/ui/src/useAsyncAction.test.tsx`.
- INV-4: a boolean in-flight flag fails `async-boolean-state`; `open` passes. Test: `packages/checks` tests.
- INV-5: no `usePending` or `usePendingAction` module remains in the apps. Test: a source scan in each app's check (the rule in INV-4 plus a grep in the task).
- INV-6: existing unit assertions and e2e scenarios for buyer, seller and admin pass unchanged. Test: app `vitest run`, `agora_env.py e2e`.
- INV-8: `vendor:check` fails when an app lockfile holds a stale integrity for a vendored tarball. Test: `scripts/vendor.test.mjs`.
- INV-7: `fe-platform` `vendor:check` passes with five tarballs. Test: `npm run check` in `fe-platform`.

## Risks / Trade-offs

- [About 90 files change across three apps] → structure only, tests unchanged, one app per agent, e2e at the end.
- [A fifth vendored package to govern] → owner decision; it has no dependency and one consumer shape (dev dependency, bin).
- [`async-boolean-state` is a name heuristic] → a new in-flight name is added to the pattern with a test; false positives are renamed, not silenced.
- [Splitting a container from its view can change render timing] → props only, no new effects; e2e covers the flows.
- [e2e is long on this machine] → one stack at a time, durations stated before each run.

## End-to-end record (2026-12-16)

Feature env `felayers` built from this branch (30 containers; overlays `payment-ledger`, `order-inventory`). 113 test modules for the admin, seller, buyer, shop, journeys and frontend feature folders: 797 passed, 81 failed. The 81 were rerun in the same env with the three frontends built from `origin/main`: 79 fail there too (missing overlays and services for those scenarios, `/dev/ui` needs `next dev`, plan listing quota) and the other 2 (`test_uif_pdp`, AI service 503) pass or fail between runs on the same code. No failure is specific to this change.
