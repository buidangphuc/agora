## MODIFIED Requirements

### Requirement: TrackingEvent carries GA client id and consent
`TrackingEvent` SHALL add `string ga_client_id = 25` and `ConsentState consent = 26` without altering any existing field, and the proto comments SHALL state that `consent` is stamped by the edge from the `agora_consent` cookie and never from the request body, and that `ga_client_id` is empty without analytics consent.

#### Scenario: New fields round trip
- **WHEN** a `TrackingEvent` with `ga_client_id="123.456"` and `consent={analytics:true, marketing:false, personalization:true, version:1}` is serialised and parsed
- **THEN** the parsed event equals the original in all fields
- **VERIFIED BY**: `contracts/platform/analytics/v1/consent_compat_test.go` "TestConsent_NewFieldsRoundTrip"

#### Scenario: Old payload stays readable
- **WHEN** bytes serialised by the previous `TrackingEvent` (fields 1-24 only) are parsed with the new schema
- **THEN** parsing succeeds, `ga_client_id` is empty, `consent` is unset and fields 1-24 are unchanged
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/tracking_test.go` `TestTrackingEnvelopeMapsToRecord`, `contexts/analytics/analytics/internal/warehouse/warehouse_test.go` `TestColumnNamesMatchSchemaOrder`

#### Scenario: New payload readable by old schema
- **WHEN** an event with fields 25 and 26 set is parsed with the previous schema
- **THEN** parsing succeeds and fields 1-24 are unchanged
- **VERIFIED BY**: `contracts/platform/analytics/v1/consent_compat_test.go` "TestConsent_NewPayloadReadableByOldSchema"

#### Scenario: Field numbers do not collide
- **WHEN** `buf breaking --against main` runs on the proto package
- **THEN** it exits 0 and `buf lint` exits 0
- **VERIFIED BY**: the CI of `contracts` (`buf lint` and `buf breaking` against the base)

#### Scenario: Field 25 and 26 are frozen
- **WHEN** a scratch copy of analytics.proto changes the name or type of field 25 or field 26 and `buf breaking --against main` runs on it
- **THEN** `buf breaking` exits non-zero
- **VERIFIED BY**: the CI of `contracts` (`buf lint` and `buf breaking` against the base)

#### Scenario: Client id comment states format and blanking
- **WHEN** the comment on `TrackingEvent.ga_client_id` is read
- **THEN** it contains `without the GA1.1. prefix` and `blanked by consumers when consent.analytics is false`
- **VERIFIED BY**: `contracts/platform/analytics/v1/consent_comments_test.go` "TestConsentComments_ClientIdStatesFormatAndBlanking"

#### Scenario: Client id without analytics consent is blanked, event kept
- **WHEN** the comment on `TrackingEvent.ga_client_id` is read
- **THEN** it contains `event is kept`, documenting that consumers blank the id and do not drop the event
- **VERIFIED BY**: `contracts/platform/analytics/v1/consent_comments_test.go` "TestConsentComments_ClientIdBlankedEventKept"

### Requirement: Channel funnel query
`AnalyticsQueryService` SHALL define admin-only `rpc GetChannelFunnel(GetChannelFunnelRequest) returns (GetChannelFunnelResponse)`. The request SHALL carry `from`, `to` (Timestamp) and optional `string seller_id`; the response SHALL carry `repeated ChannelFunnelRow rows` where each row has `source`, `medium`, `campaign` and funnel counts `impressions`, `views`, `adds`, `begin_checkouts`, `purchases` (int64). The RPC comment SHALL state scope `admin`; enforcement is by the serving service.

#### Scenario: Channel funnel messages present
- **WHEN** the descriptor of `platform.analytics.v1` is inspected
- **THEN** `GetChannelFunnelRequest` has `seller_id`, `from`, `to`, `ChannelFunnelRow` has `source`, `medium`, `campaign`, `impressions`, `views`, `adds`, `begin_checkouts`, `purchases` with int64 counts, and the service method exists
- **VERIFIED BY**: `contracts/platform/analytics/v1/consent_compat_test.go` "TestConsent_ChannelFunnelMessagesPresent"

#### Scenario: Scope documented
- **WHEN** the comment on `GetChannelFunnel` is read
- **THEN** it contains `Admin-only (scope "admin")`
- **VERIFIED BY**: `contracts/platform/analytics/v1/consent_comments_test.go` "TestConsentComments_ScopeDocumented"

#### Scenario: Non-admin is rejected
- **WHEN** a caller without scope `admin` (a seller or buyer, even with its own `seller_id`) calls `GetChannelFunnel` on a service implementing it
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
