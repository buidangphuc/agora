## Why

The seller sees a reorder point on `/seller/analytics`, but not the stock beside it, and nothing says which product is sold out and for how long. The warehouse knows both since `stock-history`.

initiative: warehouse-stock

## What Changes

- `AnalyticsQueryService.GetStockReport`: per sellable unit the stock, since when it is sold out and how long it was sold out in the last 30 days.
- The gateway routes it.
- A card "Tồn kho" on `/seller/analytics`.

## Capabilities

### New Capabilities
- `seller-stock-report`: the report and its card.

### Modified Capabilities
- `seller-analytics-access`: the rule of who may read covers the new call.

## Impact

`contracts/platform/analytics/v1`, `contexts/analytics/analytics`, `edge/gateway`, `apps/seller`. Needs `stock-history`. Runs beside step M5 of `plans/money-flows`; the shared places are in `plans/warehouse-stock/plan.md`.

## Non-goals

- Days of cover, goods that do not sell and the ABC class. They need the cash sales and come with `seller-stock-sales`.
- Editing stock on the card, a notice about low stock, paging and a new menu entry.
- Stock of listings that are not published.

## Non-functional requirements

- p95 at most 2 s for a seller with 1,000 units and 100,000 stock facts on the local warehouse.
- A failure of the report leaves the other cards of the page as they are.
- The card never shows a number that the service did not send.

## Data classification

internal: listing ids, stock numbers and times of one seller. No personal data.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Stock of a shop | Information disclosure: a competitor reads it | `analytics` serves only the seller himself and staff with `insight.view`; the app sends the id of the session and takes none from the URL |
| `analytics` | Denial of service: a huge list | At most 100 rows per answer |
| Report | Spoofing: a caller names another seller | The check uses the principal that the gateway forwards |

## Rollout and rollback

`analytics`, then the gateway, then the seller app. An app before its service shows the error state of the card only. Rollback in the opposite order; no data changes.
