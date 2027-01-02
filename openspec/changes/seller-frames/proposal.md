## Why

The seller menu is a flat list of 13 links whose names do not match the pages, and the product list hides at the end of the dashboard. Seller tables scroll sideways on a phone with the actions last, cursor lists cannot be paged back one step, and status and filters look different by screen.

initiative: ui-system (round R2, SELLER-SHELL)

## What Changes

- `WorkNav` with named groups, each link named as its page, the folded state drawn by the server.
- The product list at `/seller/products`; `/seller` is the overview.
- `PageHeader` on every seller page.
- `Table` stacked on a phone, a cursor pager with "Trang trước", `StatusTag` and `FilterBar` on all seller lists.
- A tab for cancelled orders.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ui-seller`: menu, product page, page headers, lists.
- `seller-server-paging-ui`: the tab of cancelled orders.

## Impact

`apps/seller`, `e2e`. `packages/web/ui`: `WorkNav` takes an optional `pathname`. `packages/web/tokens`: the side menu stays in view. No service, no contract.

## Non-goals

- Forms, money screens and confirmations (R3).
- The login page and the screens shown to a person without seller access.

## Non-functional requirements

- No horizontal page scroll at 375px.
- The folded menu is drawn by the server, so it does not jump after the page is shown.
- The current page, the chosen filter and the folded state are carried by ARIA states.
- No new dependency.

## Data classification

personal data: the recipient names in the order list, as today.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Products and orders of a seller | Information disclosure through the new route | `/seller/products` stands under the seller layout and checks `listing.write` like the overview; the guard test covers it |
| The folded-state cookie | Tampering | Only the value `1` folds the menu; it holds no personal data and gives no access |

## Rollout and rollback

The seller app alone. A fault is fixed forward.
