## Why

The stock card says what is sold out. It does not say what will be sold out next week, which goods lie in the shop without a buyer, and which few products bring most of the revenue. These answers need the sales, and they are right only with the cash sales in the warehouse.

initiative: warehouse-stock

## What Changes

- `GetStockReport` adds the units and the revenue of the last 30 days, the days that the stock will last and the ABC class.
- A second order of the same report: goods in stock that nobody bought for 30 days.
- The card shows the new columns and a second table "Không bán được trong 30 ngày".

## Capabilities

### New Capabilities
- `seller-stock-sales`: sales beside the stock.

### Modified Capabilities

None.

## Impact

`contracts/platform/analytics/v1`, `contexts/analytics/analytics`, `apps/seller`. Needs `seller-stock-report` and `cash-sales-in-the-warehouse`.

## Non-goals

- A forecast. `GetDemandForecast` stays as it is; the days of cover look back and not ahead.
- An order proposal, a notice and a discount for goods that do not sell.
- Classes over the whole marketplace. A class compares the goods of one seller.

## Non-functional requirements

- p95 at most 2 s for a seller with 1,000 units, 100,000 stock facts and 20,000 order lines on the local warehouse.
- The revenue of the report equals that of `GetRevenueBreakdown` for the same units and time.

## Data classification

internal: sums per product of one seller. No buyer id is read or returned.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Sales of a shop | Information disclosure: a competitor reads them | The access rule of `GetStockReport` does not change |
| Decision of the seller | Tampering: a number from too little data | No days of cover below 7 days with stock; goods count as unsold only when known for 30 days |

## Rollout and rollback

`analytics`, then the seller app. New fields only. Rollback in the opposite order.
