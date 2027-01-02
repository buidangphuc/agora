## Why

The pages were opened signed in on a running environment (`plans/ui-system/plan.md`, section 5.13). The account pages of buyer sometimes failed with React error 418, and wide tables cut off the buttons of their rows.

initiative: ui-system

## What Changes

- The `react-dom` that Next vendors gets the fix of React 19.3 for an element that is rendered a second time during hydration. `patch-next` applies it before every `next dev` and `next build`.
- The action column of a table stays at the right edge from `lg` on.
- The rows of the seller order table and of the verification queue take less width.

## Capabilities

### Modified Capabilities

- `ui-components`: hydration of a late child, and the action column of a table.

## Impact

`packages/web/scripts`, `packages/web/tokens`, `packages/web/ui`, `apps/seller`, `apps/admin`. No service, no proto.

## Non-functional requirements

- The server DOM of a page is kept when a part of it arrives after hydration started.
- At 1024 and 1280 px no row action of a table needs a sideways scroll.
- No new dependency.

## Data classification

No personal data.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| The build of the apps | Tampering: a patch of a dependency changes more than meant | The patch changes one branch, is idempotent and fails the build when the text it expects is gone |

## Rollout and rollback

Shared packages, released with the apps. A fault is fixed forward.
