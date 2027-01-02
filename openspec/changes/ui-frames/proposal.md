## Why

The four apps build their frames and lists again on each screen. There is no cursor pager, admin and shipping do not mark the current page, a failed read looks different on each money screen, the undo card shows one badge to every reader and not since when a state holds, and the catalogue does not list the components that the apps are told to use.

initiative: ui-system (round R1, UI-B)

## What Changes

- One scale of layers in the tokens: content, sticky, bar, floating, notice, overlay, toast.
- `BottomBar`, `WorkNav`, `PageHeader`, `FilterBar` and `Icon` as adapters.
- `StatusTag`, `ErrorState`, a cursor mode of `Pagination` and a stacked mode of `Table`.
- `UndoCard` shows badge and tone by reader and the time since when the state holds.
- The catalogue lists the adapters.

## Capabilities

### New Capabilities

- `ui-frames`: frames and lists shared by the four apps.

### Modified Capabilities

None.

## Impact

`packages/web/ui`, `packages/web/tokens`, `packages/web/config`, `packages/web/scripts/catalog.mjs`. The screens move to these parts in later rounds. No service, no contract.

## Non-goals

- Moving screens of an app to these parts (R2 and R3).
- Confirmation, forms and money format (`ui-controls`).

## Non-functional requirements

- Every control is at least 44 px high.
- The current page, the chosen filter and the folded state are carried by ARIA states, not by colour alone.
- The server draws the folded navigation from a cookie, so it does not jump after the page is shown.
- No new dependency: `lucide-react` is already a dependency of the UI package.

## Data classification

No personal data. The cookie of the navigation holds one flag.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| The folded state cookie | Tampering: any value is sent back | Only the value `1` folds; every other value draws the open menu |
| Cursors kept in the URL | Denial of service: a long stack makes a huge address | The stack has a limit |
| Request id in an error | Information disclosure | It is an id of the request and holds no data of a user |

## Rollout and rollback

Shared packages, released with the apps. A fault is fixed forward.
