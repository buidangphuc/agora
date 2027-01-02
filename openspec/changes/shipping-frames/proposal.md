## Why

The shipping app draws its own menu, headings, filter tabs and pager. The menu marks no page, the parcel list only goes forward and scrolls sideways on a phone, no page says that it loads, a failed read has no retry, and the shop filter asks for an id that nobody knows.

initiative: ui-system

## What Changes

- `WorkNav` replaces the top bar; the server reads its folded state from the cookie.
- `PageHeader` on every page, `FilterBar` for the states with "Xóa lọc", `StatusTag`, stacked `Table` rows and cursor `Pagination`. The list address uses `cursor` in place of `page_token`.
- The typed shop filter goes. A shop is shown by its name, which filters the list.
- `ErrorState` with retry for a failed read, and a loading placeholder.

## Capabilities

### Modified Capabilities
- `shipping-app`: the shared frames.

## Impact

`apps/shipping` and one e2e scenario. The app now also reads `ShopService.BatchGetShops`. No service, no proto, no migration.

## Non-goals

- A search for shops by name.
- The move dialog, which keeps its retry of the same request and its result per parcel.
- A request id in the error state: the session does not hand it to the app.

## Non-functional requirements

- One page reads shop names with one call per 100 ids. A failed read shows the ids and does not fail the page. A page waits for the names at most 800 ms, then shows the ids.

## Data classification

No personal data is added. Shop names are public.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Parcel list | Information disclosure: the way back is kept in the address | Only opaque cursors are added; the access log writes no query |
| Menu cookie | Tampering: a changed value | Only "1" folds the menu; no other use |
| Shop names | Elevation: a new read of the app | `BatchGetShops` is a public read with `shop.read` |

## Rollout and rollback

One release of `shipping`. A fault is fixed forward.
