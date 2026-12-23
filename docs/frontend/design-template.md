# Tech design: <change-id>

<!--
Layout of every OpenSpec design.md that touches `packages/web` or an app in `apps/`.
Fill these seven sections in this order; write "N/A" under 4, 5 and 6 when they do not apply.
- Design explains HOW for confirmed requirements. It adds no behaviour: a screenshot shows visible states and layout only. Focus moves, scroll resets, validation and unseen states that nobody asked for go under "Open questions", never into constraints, tasks or tests.
- Link the proposal and specs; do not repeat them. Use tables, bullets and TypeScript, no paragraph longer than two sentences.
- Why and the alternatives go to an ADR (docs/frontend/adr/); keep one link line here.
Delete these comments when filling in.
-->

## 1. Architecture and hard constraints

- **Direction / ADR:** <one sentence; link the ADRs>
- **Hard constraints (ticked in review):**
  - [ ] HC-1 (ADR-NNNN): <layer or boundary rule, server/client split, ...>

## 2. State and data flow

| Data / State | Owner | Type | Lifecycle / Invalidation |
|---|---|---|---|
| `<name>` | <loader in `lib/`, URL param, `useStepperEngine`, component state> | Server / URL / Local | <created when, reset or invalidated by> |

One owner per piece of state; no mirrored copies.

## 3. Contracts

```ts
export type <Name>ViewProps = {};
export function <mapper>(wire: <WireType>): <ViewModel>;
```

## 4. Backend calls and error matrix

- **Calls:** `<client>.<rpc>` through `lib/` or a server action: <cache, revalidation>.

| Case | What the user sees | State after |
|---|---|---|
| `invalid_argument` (400) | | |
| `conflict` (409) | | |
| `unavailable` / `internal` (5xx) | | |
| Timeout or dropped connection | | |
| Double submit | | |
| Result arrives after the user moved on | | |

## 5. UI structure and edge cases

| Block (screenshot or spec source) | Component from the catalog | Props / data | Confirmed behaviour or open question |
|---|---|---|---|

- **Edge cases:** <375 px width, long text, empty list, missing image, keyboard order>.
- **Open questions:** <unspecified interactions; not tasks>.

## 6. Side effects and rollout

- **Analytics, URL, logging:** <event names, query params; no personal data>.
- **Flag and fallback:** `<flag>`: <on, off>.

## 7. File impact and testable invariants

- `[NEW]` `<path>`: <responsibility, one line>
- `[MOD]` `<path>`: <contract or structure change, one line>

- INV-1: <statement that always holds>. Test: `<test file or task id>`.
