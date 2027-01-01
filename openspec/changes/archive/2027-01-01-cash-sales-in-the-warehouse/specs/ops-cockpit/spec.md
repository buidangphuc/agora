## MODIFIED Requirements

### Requirement: Orders and GMV over 24h come from order facts

`analytics` SHALL expose an admin-scoped `GetPlatformOrderSummary(window)` RPC that
aggregates `order_facts_net` (fed by `order.events`) into the number of distinct sales (orders paid online in the window, and cash orders completed in it)
and the GMV (`SUM(line_amount)`, minor units) for the window, without cancelled and refunded sales, and a
`ListRecentOrders(limit)` RPC returning the latest sales (order id, seller id,
total, and the time of the sale as paid_at; no buyer PII). The gateway cockpit handler SHALL call them with a fixed
24h window and limit and copy the results into `total_orders_24h`,
`total_revenue_24h` and `recent_orders`, without computing business numbers itself.

#### Scenario: A paid order shows up in the 24h figures

- **WHEN** a buyer places and pays an order of 2 × 150,000 ₫ and the event is ingested
- **THEN** within 30 s `total_orders_24h` increases by 1, `total_revenue_24h` increases
  by 300,000 and `recent_orders` lists that order id first

#### Scenario: Analytics unavailable leaves the figures empty

- **WHEN** `analytics` is unreachable
- **THEN** `total_orders_24h` and `total_revenue_24h` are `null`, `recent_orders` is
  empty, and the rest of the response is still returned
- **VERIFIED BY**: `edge/gateway/internal/edge/cockpit_test.go` `TestCockpitAnalyticsUnavailable`

#### Scenario: A cancelled order leaves the 24h figures
- **WHEN** one of two orders paid in the window is cancelled
- **THEN** `GetPlatformOrderSummary` counts 1 order with the GMV of the other order, and `ListRecentOrders` lists only the other order
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/net_orders_test.go` `TestCancelledOrderLeavesThePlatformFigures`
