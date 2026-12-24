# FE-0007: Feature layers and a headless stepper engine

Status: accepted, 2026-12-16. `@fe-platform/api-client` was replaced by `@fe-platform/contract`: FE-0010.

Concern: boundary, orchestration

Change: `openspec/changes/archive/2026-12-17-fe-platform-design-standards`

## Context

The platform checked imports between packages and apps but not inside an app. `packages/web/template/lib/` held server-only loaders next to pure mappers, and one mapper imported a formatter from a server-only loader. The apps have no shared way to track a multi-step client flow; each would grow its own booleans. `bds-fe-portal` solved both in its `CreateFlowV2` (pure `domain/`, props-only views, a headless stepper), with the checks written as one test for one feature.

## Decision

- App code SHALL be layered: `page.tsx` and server actions load and orchestrate; `*View.tsx` renders from props; `domain/` holds pure functions; `lib/` holds loaders, guards and session.
- The layers SHALL be enforced for every file by `packages/web/scripts/check-boundaries.mjs` (rules `view-imports-data` and `domain-imports-framework`), not by a test per feature.
- `@fe-platform/ui` SHALL provide `useStepperEngine`, a headless hook on a pure reducer. A multi-step client flow SHALL use it instead of ad-hoc boolean flags. It SHALL NOT import a form library, the api-client or any app code.
- A flow whose steps live in the URL and render on the server (the buyer checkout) SHALL keep that model; the engine is for client flows only.

## Alternatives considered

- **A boundary test per feature (the portal's approach):** rejected; every new feature would need its own copy and could forget it.
- **A deny-list for views:** rejected; it cannot see what a `lib/` module imports transitively, so views take an allow-list.
- **Copy the portal engine as is:** rejected; its `validatedSteps` did not gate `goTo`, its invalidation read state through a closure, it carried unused step fields and it reported errors through react-hook-form callbacks.
- **Wait for a first client flow before writing the engine:** rejected by the owner, who wants the standard in place first.

## Hard constraints

- A `*View.tsx` file imports only `react`, `next/link`, `next/image`, `@fe-platform/ui`, `@fe-platform/tokens`, `domain/`, `components/`, other views and types.
- A `domain/` file imports no React, Next, `@fe-platform/ui`, `@fe-platform/session`, `@fe-platform/analytics`, `server-only`, `lib/`, `app/` or `components/` code.
- Flow state is one status union (`idle`, `validating`, `submitting`, `error`); a result that arrives after navigation, reset or unmount is dropped; `next` and `submit` cannot run twice at once; `goTo` cannot skip an unvalidated step.

## Verification

- `npm run boundaries`, with rule tests in `packages/web/scripts/checks.test.mjs`. The checker reads imports with the TypeScript parser, not regular expressions.
- `packages/web/ui/src/stepperReducer.test.ts` and `useStepperEngine.test.tsx`.

## Consequences

- A view can be rendered from a fixture, and a flow bug is read from one status value and one reducer.
- `domain/` may import enums and view types from `@fe-platform/contract`, which client components may import too (FE-0010; until 2026-12-23 this was the server-only `@fe-platform/api-client`).
- The rules apply to `packages/web` only until the three apps adopt the checker (separate change).
- Reopen the engine decision if no flow uses it by the time a second client flow ships without it.
