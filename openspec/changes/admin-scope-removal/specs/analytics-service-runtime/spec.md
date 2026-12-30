## MODIFIED Requirements

### Requirement: The query service authorizes in each handler and does not leak internal errors

Each `AnalyticsQueryService` handler SHALL authorize before any repository call: seller RPCs (`GetSellerFunnel`, `GetRevenueBreakdown`, `GetDemandForecast`) SHALL return `Unauthenticated` for no or anonymous principal, SHALL allow a user whose id equals `seller_id` or a principal holding the exact permission `insight.view`, and SHALL return `PermissionDenied` otherwise; admin RPCs (`GetPlatformOrderSummary`, `ListRecentOrders`, `GetTrackingQualityReport`, `GetRecommendationPerformance`, `GetChannelFunnel`) SHALL require the exact permission `insight.view`. An error that is not a gRPC status or a mapped sentinel SHALL reach the caller as `Internal` with the message `internal error`; a context cancellation SHALL map to `Canceled` and a deadline to `DeadlineExceeded`. Clients SHALL NOT depend on the text of `PermissionDenied` and `Internal` errors, which changed from `insufficient_scope: missing "admin"` and driver-derived text to the SDK's `missing scope` and `internal error`; only the status code is contract.

#### Scenario: A seller reads their own funnel
- **WHEN** a user principal `s1` calls `GetSellerFunnel` for `seller_id=s1`
- **THEN** the response is the funnel and the repository is called once
- **VERIFIED BY**: `analytics` `internal/rpc` `TestSellerReadsOwnFunnel`

#### Scenario: A seller cannot read another seller's revenue
- **WHEN** a user principal `s1` calls `GetRevenueBreakdown` for `seller_id=s2`
- **THEN** the call returns `PermissionDenied` and the repository is called 0 times
- **VERIFIED BY**: `analytics` `internal/rpc` `TestSellerCannotReadAnotherSellersRevenue`

#### Scenario: An anonymous caller is unauthenticated
- **WHEN** an anonymous principal calls `GetDemandForecast`
- **THEN** the call returns `Unauthenticated` and the repository is called 0 times
- **VERIFIED BY**: `analytics` `internal/rpc` `TestAnonymousCallerIsUnauthenticated`

#### Scenario: An admin reads any seller
- **WHEN** a principal with permission `insight.view` calls `GetSellerFunnel` for `seller_id=s9`
- **THEN** the response is the funnel for `s9`
- **VERIFIED BY**: `analytics` `internal/rpc` `TestAdminReadsAnySeller`

#### Scenario: A service principal without admin is denied
- **WHEN** a service principal with scope `analytics.read` calls `GetSellerFunnel` for `seller_id=s1`
- **THEN** the call returns `PermissionDenied`
- **VERIFIED BY**: `analytics` `internal/rpc` `TestServicePrincipalWithoutAdminIsDenied`

#### Scenario: An admin RPC requires the exact admin scope
- **WHEN** a user principal with scope `insight.view:read` calls `GetPlatformOrderSummary`
- **THEN** the call returns `PermissionDenied`
- **VERIFIED BY**: `analytics` `internal/rpc` `TestAdminRPCsRequireExactAdminScope`

#### Scenario: A repository error does not leak driver text
- **WHEN** the repository returns an error whose text contains `duckdb: IO Error /data/analytics.duckdb`
- **THEN** the caller gets `Internal` with the message `internal error`
- **VERIFIED BY**: `analytics` `internal/rpc` `TestRepositoryErrorDoesNotLeak`

#### Scenario: A cancelled caller gets Canceled
- **WHEN** the request context is cancelled while the repository call is running
- **THEN** the call returns `Canceled`
- **VERIFIED BY**: `analytics` `internal/rpc` `TestCancelledContextMapsToCanceled`

#### Scenario: An unsupported capability is unavailable
- **WHEN** an admin calls `GetChannelFunnel` and the repository returns `query.ErrUnsupported`
- **THEN** the call returns `Unavailable` with the message `not available on this warehouse`
- **VERIFIED BY**: `analytics` `internal/rpc` `TestUnsupportedCapabilityIsUnavailable`

#### Scenario: An invalid window is rejected before the repository
- **WHEN** an admin calls `GetTrackingQualityReport` with `window_hours=0`
- **THEN** the call returns `InvalidArgument` and the repository is called 0 times
- **VERIFIED BY**: `analytics` `internal/rpc` `TestInvalidWindowIsRejectedBeforeRepository`
