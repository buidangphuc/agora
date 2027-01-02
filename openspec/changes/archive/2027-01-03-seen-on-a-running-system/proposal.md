## Why

The pages were opened signed in on a running environment (`plans/ui-system/plan.md`, section 5.13). The account pages of buyer sometimes failed with React error 418, and wide tables cut off the buttons of their rows.

initiative: ui-system

## What Changes

- The `react-dom` that Next vendors gets the fix of React 19.3 for an element that is rendered a second time during hydration. `patch-next` applies it before every `next dev` and `next build`.
- The action column of a table stays at the right edge from `lg` on.
- The rows of the seller order table and of the verification queue take less width, and the order list shows the total and the status before the product. The overview of shipping names a failed delivery "Giao thất bại".
- A stacked row leaves out a cell with nothing in it, and the seller order list names a deadline only for an order that waits.
- Admin pages take their padding from the shell, the shipping overview draws one card for each number, the cockpit says in plain words that the metrics source is down, and `/checkout` has a level-1 heading.
- Open syllables with oa, oe and uy carry the tone mark on the first vowel, and `fe-checks ui` refuses the other spelling.

## Capabilities

### Modified Capabilities

- `admin-kyc-queue-ui`: the spelling of its alert.
- `ui-components`: hydration of a late child, the action column and the stacked cells of a table, one spelling, page padding, the shipping overview.
- `buyer-screens`, `ops-cockpit`, `order-lifecycle-ui`: the heading of the checkout, the cockpit notice, the deadline in the seller list.
- `ui-seller`, `seller-server-paging-ui`, `seller-listing-status-ui`, `promotion-admin-vouchers`: spelling of their texts.

## Impact

`packages/web/scripts`, `packages/web/tokens`, `packages/web/ui`, `apps/seller`, `apps/admin`, `apps/buyer`, `apps/shipping`, `packages/web/checks`, `e2e` page objects. No service, no proto.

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
