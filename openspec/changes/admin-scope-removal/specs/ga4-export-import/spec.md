## MODIFIED Requirements

### Requirement: Ops can read the funnel split by acquisition channel
`AnalyticsQueryService.GetChannelFunnel` (admin-only, provided by `ga4-consent-contract`; request: `from`, `to` (Timestamp) + optional `seller_id`; response `repeated ChannelFunnelRow rows` of `{source, medium, campaign, impressions, views, adds, begin_checkouts, purchases}` int64) SHALL return impressions, views, adds, begin_checkouts and purchases (distinct `transaction_id`) per (`source`, `medium`, `campaign`) over a window, computed from `tracking_events_attributed`. Orders and revenue figures, if shown, SHALL come only from `order_facts`; no query SHALL sum revenue from GA4 data. It SHALL require the permission `insight.view`; the gateway SHALL gate it at the edge. Over a 30-day window it SHALL answer with p95 latency under 2 s.

#### Scenario: A seller filter narrows the funnel
- **WHEN** an admin requests the channel funnel with `seller_id` = S for events of sellers S and T
- **THEN** every returned count includes only events of seller S
- **VERIFIED BY**: contexts/analytics/analytics/internal/rpc/channel_funnel_test.go

#### Scenario: Counts are split by channel
- **WHEN** an admin requests the channel funnel for seeded events of two campaigns, 4 views for `spring` and 2 for `summer`
- **THEN** `rows` has a `spring` ChannelFunnelRow with `views` = 4 and a `summer` row with `views` = 2
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/channel_funnel_test.go` `TestChannelFunnel_CountsAreSplitByChannel`

#### Scenario: Funnel query meets p95 latency
- **WHEN** an admin calls `GetChannelFunnel` 100 times with `from`/`to` spanning a 30-day window seeded with 1,000,000 `tracking_events`
- **THEN** the p95 latency is under 2 seconds
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/channel_funnel_test.go` `TestChannelFunnel_FunnelQueryMeetsP95Latency`

#### Scenario: A window with no events returns no rows
- **WHEN** an admin requests the channel funnel for a window with no events
- **THEN** `rows` is empty and the call succeeds
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/channel_funnel_test.go` `TestChannelFunnel_AWindowWithNoEventsReturnsNoRows`

#### Scenario: An invalid window is rejected
- **WHEN** an admin requests the channel funnel with `from` later than `to`
- **THEN** the call fails with `invalid_argument`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/channel_funnel_wire_test.go` `TestChannelFunnel_AnInvalidWindowIsRejected_Wire`

#### Scenario: Only admins can read the channel funnel
- **WHEN** an anonymous client and then a logged-in buyer request the channel funnel through the gateway
- **THEN** the gateway answers HTTP 401 and then HTTP 403, and a direct call without permission `insight.view` returns PERMISSION_DENIED with no rows
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_edge_test.go` `TestOnlyAdminsCanReadTheChannelFunnel_EdgeRejects`

#### Scenario: Revenue is never read from GA4 data
- **WHEN** `ga4_sessions` and `ga4_events_daily` hold purchase values and `order_facts` holds a different total
- **THEN** every revenue query returns the `order_facts` total
- **VERIFIED BY**: contexts/analytics/analytics/internal/rpc/channel_funnel_test.go
