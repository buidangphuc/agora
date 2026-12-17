## Context

See proposal.md. `fe-platform` already has four import rules in `scripts/check-boundaries.mjs`, a generated catalog and a single `npm run check`. `templates/app` is server-rendered: pages load through `lib/` and post through server actions; it has no client feature. `templates/app/lib/` mixes server-only loaders (`products`, `guard`, `session`) with pure mappers and labels (`cart`, `checkout`, `orders`, `money`, `order-status`, `payment-methods`, `auth-errors`), and `lib/money.ts` imports a formatter from the server-only `lib/products.ts`. `@fe-platform/ui` already exports a visual `Stepper` and a `StepStatus` type.

## Goals / Non-Goals

**Goals:** a design template and ADR template for frontend changes; layer rules checked by a command; a reusable headless multi-step engine; the template app as a conforming reference.
**Non-Goals:** see proposal.md.

## Decisions

1. **Layers inside an app.** `page.tsx` (and server actions) load and orchestrate; `*View.tsx` renders from props; `domain/` holds pure functions (mappers, labels, parsing, step order). `lib/` keeps loaders, guards and session. Alternative, a `features/<name>/{domain,ui}` tree: rejected for the template, which has too few screens; the rules are path based so an app may nest them under a feature folder.
2. **Rule `view-imports-data`.** A file whose name ends in `View.tsx` may import only: `react`, `next/link`, `next/image`, `@fe-platform/ui`, `@fe-platform/tokens`, a path containing `/domain/` or starting with `./domain/`, a path containing `/components/`, and a sibling or relative file whose name ends in `View`. A type-only import (`import type`) is always allowed. Everything else is a violation. An allow-list, because a deny-list cannot see what a `lib/` module imports transitively.
3. **Rule `domain-imports-framework`.** A file under a `domain/` directory must not import `react`, `react-dom`, `next` or `next/*`, `@fe-platform/ui`, `@fe-platform/session`, `server-only`, or a path containing `/lib/`, `/app/` or `/components/`. `@fe-platform/api-client` stays allowed for view types and enums; `domain/` is therefore server-side or shared-type code, and a client component still cannot import the api-client (existing rule). Type-only imports are allowed.
4. **Test files** (`*.test.ts[x]`) are exempt from both rules.
5. **Engine shape.** Two files in `packages/ui/src`: `stepperReducer.ts` (pure) and `useStepperEngine.ts` (`"use client"`). Names avoid the existing `StepStatus`:

   ```ts
   export type FlowStatus = "idle" | "validating" | "submitting" | "error";
   export type StepOutcome =
     | { ok: true }
     | { ok: false; kind: "field"; fieldErrors: Record<string, string>; message?: string }
     | { ok: false; kind: "system"; message: string };
   export type FlowStep<Id extends string, Values> = {
     id: Id;
     validate?: (values: Values, signal: AbortSignal) => StepOutcome | Promise<StepOutcome>;
   };
   export type StepperEngine<Id extends string> = {
     current: Id; status: FlowStatus; validated: ReadonlySet<Id>;
     fieldErrors: Record<string, string>; error: string | null; isBusy: boolean;
     next: () => Promise<boolean>; back: () => boolean; goTo: (id: Id) => boolean;
     invalidateFrom: (id: Id) => void;
     submit: (task: (signal: AbortSignal) => StepOutcome | undefined | Promise<StepOutcome | undefined>) => Promise<boolean>;
     reset: () => void;
   };
   export function useStepperEngine<Id extends string, Values>(options: {
     steps: readonly FlowStep<Id, Values>[]; getValues: () => Values; initial?: Id;
   }): StepperEngine<Id>;
   ```
6. **Differences from the portal engine.** Step order is the `steps` array (no separate resolver); `goTo` enforces `validated`; invalidation is a reducer action (`invalidateFrom`), so it never reads stale state; field errors live in engine state, so no form library is assumed; unused `fields`, `headerTitle` and `Component` are dropped; client and remote validation are one `validate` that receives an `AbortSignal`.
7. **Late results.** Every `next`, `back`, `goTo`, `invalidateFrom`, `reset` and unmount bumps a generation counter and aborts the pending controller; a result whose generation is not current is ignored.
8. **Locking.** `next` and `submit` take a ref lock synchronously before their first await; a call while locked returns `false`.
9. **Template moves.** `lib/{cart,checkout,orders,money,order-status,payment-methods,auth-errors}.ts` move to `domain/`. `formatPrice` moves from `lib/products.ts` to `domain/money.ts`; `lib/products.ts` imports it. `lib/views.test.ts` moves to `domain/views.test.ts`. The reference pages named in `AGENTS.md` (`products`, `dashboard`) and the checkout page render through `ProductsView.tsx`, `DashboardView.tsx` and `CheckoutView.tsx` beside their `page.tsx`; server actions reach a view as props.
10. **Docs.** `docs/design-template.md` is the only frontend `design.md` layout; `openspec/config.yaml` rules name it for changes that touch `fe-platform` or a `team-frontend*` app. ADR-0007 records decisions 1 to 8.
11. **Release.** Minor changeset for `@fe-platform/ui`; `npm run catalog`; `npm run vendor` and the three apps' lockfiles refreshed.

## State & Data Flow

| Data / State | Owner | Type | Lifecycle / Invalidation |
|---|---|---|---|
| current step, status, validated set, field errors | `stepperReducer` via `useStepperEngine` | Local | created on mount; `reset` returns to initial; `invalidateFrom` clears a step and its successors |
| form values | caller (`getValues`) | Local | not stored by the engine |
| pending validation or submit | `AbortController` in a ref | Local | aborted on navigation, invalidation, reset, unmount |

## Error Matrix (engine)

| Case | Behaviour | State after |
|---|---|---|
| `validate` returns field errors | `next` resolves `false`, errors exposed | `idle`, same step, `fieldErrors` set |
| `validate` or `submit` returns a system error, or throws | resolves `false` | `error`, same step, `error` set |
| Result arrives after navigation or reset | ignored | unchanged |
| Second `next` or `submit` while one runs | resolves `false` immediately | unchanged |
| `goTo` a step with an unvalidated predecessor | returns `false` | unchanged |

## Testable Invariants

- INV-1: a `*View.tsx` file importing loader, session, api-client or navigation code fails `npm run boundaries`. Test: `scripts/checks.test.mjs`.
- INV-2: a `domain/` file importing React, Next, ui, `lib/` or `server-only` fails `npm run boundaries`. Test: `scripts/checks.test.mjs`.
- INV-3: `templates/app` has zero boundary violations after the moves. Test: `npm run boundaries`.
- INV-4: the reducer never advances without marking the step validated, and `invalidateFrom` removes the step and every later one. Test: `packages/ui/src/stepperReducer.test.ts`.
- INV-5: a concurrent `next` or `submit` returns `false` and runs the task once. Test: `packages/ui/src/useStepperEngine.test.tsx`.
- INV-6: a validation result that resolves after `back`, `goTo`, `reset` or unmount does not change state. Test: `useStepperEngine.test.tsx`.
- INV-7: `goTo` refuses a step whose predecessors are not all validated. Test: `useStepperEngine.test.tsx`.

## Risks / Trade-offs

- [The engine has no consumer yet] → accepted by the owner; kept small, headless and fully tested; ADR-0007 states the reopen condition (remove if no flow adopts it).
- [An allow-list for views is strict] → type imports and `components/` are allowed; a missing case is added to the rule with a test, not silenced.
- [Vendored tarballs change for three apps] → mechanical; `vendor:check` guards it.
