# seller-analytics-access Specification

## Purpose
Defines who may read a seller's analytics (funnel, revenue breakdown, demand forecast)
from `analytics`.

## Requirements

### Requirement: A seller can read only their own analytics

`GetSellerFunnel`, `GetRevenueBreakdown`, `GetDemandForecast` and `GetStockReport` SHALL require an
authenticated principal and SHALL serve a request only when the principal is a user whose
id equals the requested `seller_id`, or carries the permission `insight.view`. An anonymous caller
SHALL get `Unauthenticated`; any other caller SHALL get `PermissionDenied` with no data.
The check SHALL be enforced in `analytics` (the data owner) using the
gateway-forwarded principal; the gateway stays a plain forwarder.

#### Scenario: A seller reads their own funnel

- **WHEN** a signed-in seller requests `GetSellerFunnel` for their own id
- **THEN** the funnel is returned
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/handler_test.go` `TestSellerReadsOwnFunnel`

#### Scenario: A seller cannot read another seller's revenue

- **WHEN** seller A requests `GetRevenueBreakdown` with seller B's id through the gateway
- **THEN** the gateway returns `permission_denied` and no revenue figures
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/handler_test.go` `TestSellerCannotReadAnotherSellersRevenue`; `edge/gateway/internal/edge/sanitize_test.go` `TestUpstreamErrorMessagesAreSanitisedAtTheEdge`

#### Scenario: An anonymous caller is rejected

- **WHEN** `GetDemandForecast` is called through the gateway with no token
- **THEN** the gateway returns `unauthenticated`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/handler_test.go` `TestAnonymousCallerIsUnauthenticated`

#### Scenario: An admin can read any seller

- **WHEN** a principal with the permission `insight.view` requests `GetSellerFunnel` for any seller
- **THEN** the funnel is returned
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/handler_test.go` `TestAdminReadsAnySeller`

#### Scenario: A seller cannot read another seller's stock

- **WHEN** seller A requests `GetStockReport` with seller B's id, and an anonymous caller requests it
- **THEN** the first gets `PermissionDenied`, the second `Unauthenticated`, and no stock is read
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/stock_test.go` `TestStockReportAccess`
