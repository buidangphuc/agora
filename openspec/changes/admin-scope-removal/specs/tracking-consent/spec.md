## MODIFIED Requirements

### Requirement: Channel funnel query
`AnalyticsQueryService` SHALL define admin-only `rpc GetChannelFunnel(GetChannelFunnelRequest) returns (GetChannelFunnelResponse)`. The request SHALL carry `from`, `to` (Timestamp) and optional `string seller_id`; the response SHALL carry `repeated ChannelFunnelRow rows` where each row has `source`, `medium`, `campaign` and funnel counts `impressions`, `views`, `adds`, `begin_checkouts`, `purchases` (int64). The RPC comment SHALL state permission `insight.view`; enforcement is by the serving service.

#### Scenario: Channel funnel messages present
- **WHEN** the descriptor of `platform.analytics.v1` is inspected
- **THEN** `GetChannelFunnelRequest` has `seller_id`, `from`, `to`, `ChannelFunnelRow` has `source`, `medium`, `campaign`, `impressions`, `views`, `adds`, `begin_checkouts`, `purchases` with int64 counts, and the service method exists
- **VERIFIED BY**: `contracts/platform/analytics/v1/consent_compat_test.go` "TestConsent_ChannelFunnelMessagesPresent"

#### Scenario: Scope documented
- **WHEN** the comment on `GetChannelFunnel` is read
- **THEN** it contains `Admin-only (permission `insight.view`)`
- **VERIFIED BY**: `contracts/platform/analytics/v1/consent_comments_test.go` "TestConsentComments_ScopeDocumented"

#### Scenario: Non-admin is rejected
- **WHEN** a caller without permission `insight.view` (a seller or buyer, even with its own `seller_id`) calls `GetChannelFunnel` on a service implementing it
- **THEN** the call returns PERMISSION_DENIED and no rows
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/channel_funnel_test.go` `TestChannelFunnel_OnlyAdminsCanReadTheChannelFunnel`, `edge/gateway/internal/edge/policy_edge_test.go` `TestOnlyAdminsCanReadTheChannelFunnel_EdgeRejects`

#### Scenario: Empty seller means all sellers
- **WHEN** an admin calls `GetChannelFunnel` with empty `seller_id`
- **THEN** rows aggregate over every seller; with `seller_id` set they cover only that seller
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/channel_funnel_test.go` `TestChannelFunnel_ASellerFilterNarrowsTheFunnel`

#### Scenario: Invalid date range
- **WHEN** an admin calls `GetChannelFunnel` with `from` after `to`
- **THEN** the call returns INVALID_ARGUMENT
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/channel_funnel_test.go` `TestChannelFunnel_AnInvalidWindowIsRejected`

#### Scenario: Empty range returns no rows
- **WHEN** an admin calls `GetChannelFunnel` over a range with no events
- **THEN** the response has zero rows and no error
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/channel_funnel_test.go` `TestChannelFunnel_AWindowWithNoEventsReturnsNoRows`

#### Scenario: Buf checks pass with new RPC
- **WHEN** `buf lint` and `buf breaking --against main` run
- **THEN** both exit 0 (the RPC and messages are additive)
- **VERIFIED BY**: the CI of `contracts` (`buf lint` and `buf breaking` against the base)
