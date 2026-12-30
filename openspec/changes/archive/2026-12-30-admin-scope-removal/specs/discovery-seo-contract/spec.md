## MODIFIED Requirements

### Requirement: Search performance query
The analytics proto SHALL add `rpc GetSearchPerformance(GetSearchPerformanceRequest) returns (GetSearchPerformanceResponse)` to `AnalyticsQueryService`, mirroring `GetRecommendationPerformance`. `GetSearchPerformanceRequest` SHALL have `uint32 window_hours = 1` (1 to 168, 0 means 24). `GetSearchPerformanceResponse` SHALL have `repeated RecommendationPerformanceRow rows = 1`, `uint32 window_hours = 2` (the effective window) and `uint32 attribution_window_hours = 3`, with the comments stating that every row has `placement_id = search_results`, that the call is admin-only (permission `insight.view`) and that it carries no per-user data. The gateway SHALL route it with `insight.view` exactly as `GetRecommendationPerformance`.

#### Scenario: RPC and messages present
- **WHEN** the descriptors of `AnalyticsQueryService` and the two new messages are inspected
- **THEN** the service has `GetSearchPerformance` taking `GetSearchPerformanceRequest` and returning `GetSearchPerformanceResponse`, the request has `window_hours=1 uint32`, the response has `rows=1 repeated RecommendationPerformanceRow`, `window_hours=2 uint32` and `attribution_window_hours=3 uint32`, and `GetRecommendationPerformance*` messages are unchanged
- **VERIFIED BY**: `contracts/platform/analytics/v1/discovery_compat_test.go` "TestDiscovery_GetSearchPerformanceShape"

#### Scenario: Window and admin semantics are documented
- **WHEN** the comments on the RPC and on `window_hours` are read
- **THEN** they contain the texts `Admin-only (permission `insight.view`)`, `search_results`, `0 = 24`, `1..168` and `values above 168 are rejected with INVALID_ARGUMENT`
- **VERIFIED BY**: `contracts/platform/analytics/v1/discovery_compat_test.go` "TestDiscovery_GetSearchPerformanceDocumented"

#### Scenario: Non-admin caller is denied at the gateway
- **WHEN** an anonymous client, a logged-in buyer without `insight.view`, and an admin caller each call `GetSearchPerformance` through the gateway policy check
- **THEN** the anonymous call is rejected as unauthenticated, the buyer call as permission denied, and the admin caller passes the policy check (`insight.view`)
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_test.go` "TestPolicy_GetSearchPerformanceAdminOnly"

#### Scenario: Admin procedure set includes the new RPC
- **WHEN** the pinned set of admin procedures in the gateway policy test is read
- **THEN** it lists `AnalyticsQueryServiceGetSearchPerformanceProcedure`, and the test fails if the procedure is absent from the policy map
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_test.go` "TestAdminProceduresPinnedSet"

#### Scenario: Response semantics are documented
- **WHEN** the comments on `GetSearchPerformanceResponse.rows` and `attribution_window_hours` are read
- **THEN** they contain the texts `rows is empty when the window has no search impressions` and `attribution_window_hours is the attribution window used for purchases`
- **VERIFIED BY**: `contracts/platform/analytics/v1/discovery_compat_test.go` "TestDiscovery_GetSearchPerformanceResponseDocumented"
