## MODIFIED Requirements

### Requirement: Admin-only RPCs are gated at the edge

`gateway` SHALL gate every staff procedure by exactly one permission of the catalogue in its policy map, among them
`kyc.decide` on `VerificationService/ReviewKyc`, `audit.view` on `AuditService/QueryAuditLog`, `order.force_cancel` on
`OrderService/ForceFailSaga`, `dispute.decide` on `EngagementService/ResolveDispute`, and `insight.view` on
`AnalyticsQueryService/GetTrackingQualityReport` and `AnalyticsQueryService/GetRecommendationPerformance`. An anonymous caller SHALL receive
`unauthenticated` (HTTP 401). A verified caller without the permission, or one that is not a user, SHALL receive `permission_denied` (HTTP 403).

#### Scenario: Anonymous call to an admin-only RPC

- **WHEN** an anonymous client calls `QueryAuditLog`, `ReviewKyc` or `ResolveDispute` through the gateway
- **THEN** the gateway answers HTTP 401
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_test.go` `TestRequireProcedureScope`

#### Scenario: Buyer call to an admin-only RPC

- **WHEN** a logged-in buyer calls `QueryAuditLog`, `ReviewKyc` or `ResolveDispute` through the gateway
- **THEN** the gateway answers HTTP 403
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_test.go` `TestRequireProcedureScope`

#### Scenario: Admin may query the audit log

- **WHEN** the seeded admin, who holds the whole catalogue as the owner, calls `QueryAuditLog` through the gateway
- **THEN** the request succeeds with an events list
- **VERIFIED BY**: `contexts/audit/audit/internal/rpc/audit_test.go` `TestQueryAuditLogAdminOnly`, `edge/gateway/internal/edge/audit_test.go` `TestQueryAuditLogForwardsFilters`

#### Scenario: A buyer cannot force-fail their own order

- **WHEN** a buyer calls `ForceFailSaga` through the gateway on their own `Pending` order
- **THEN** the gateway answers HTTP 403 and the order is still `Pending` with its stock still held
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_test.go` `TestOrderHandler_ForceFailSaga_AdminOnly`

### Requirement: AccountAdminService.CreateLabeler is routed and gated on admin at the edge

`gateway` SHALL route `AccountAdminService/CreateLabeler` to identity through a forwarder in the existing AccountAdmin forwarding file and SHALL require the permission `staff.manage` before forwarding, the same gate as the other admin-only AccountAdmin RPCs. The gateway SHALL forward the resolved principal as trusted metadata exactly as for the other routes and SHALL NOT forward a principal supplied by the client. The response fields `user_id` and `one_time_password` SHALL pass through unchanged. The gateway SHALL NOT log the request or response body, and in particular SHALL NOT log `one_time_password`. An anonymous caller SHALL receive `unauthenticated` (HTTP 401); a verified caller without `staff.manage`, including buyer, seller and labeler, SHALL receive `permission_denied` (HTTP 403) and identity SHALL receive no call. When identity is stopped the gateway SHALL answer `unavailable` (HTTP 503) without host, port or dial text.

#### Scenario: An admin creates a labeler through the gateway
- **WHEN** the seeded admin calls `CreateLabeler` with identifier `labeler.one@example.com` through the gateway
- **THEN** the gateway answers HTTP 200, the body carries the `user_id` and `one_time_password` returned by identity unchanged, and identity received the admin's principal id and the permission `staff.manage`
- **VERIFIED BY**: `gateway` `internal/edge` `TestCreateLabelerForwardsPrincipalAndPassesResponse`

#### Scenario: The gateway never logs the one-time password
- **WHEN** the seeded admin calls `CreateLabeler` through the gateway and identity returns a known one-time password
- **THEN** the gateway's captured log output contains neither that password nor the request or response body
- **VERIFIED BY**: `gateway` `internal/edge` `TestCreateLabelerDoesNotLogOneTimePassword`

#### Scenario: Buyer, seller and labeler tokens are refused
- **WHEN** a logged-in buyer, a logged-in seller and a logged-in labeler each call `CreateLabeler` through the gateway
- **THEN** the gateway answers HTTP 403 to all three calls and identity receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestCreateLabelerNeedsAdminScope`

#### Scenario: An anonymous caller is refused
- **WHEN** a request without a token calls `CreateLabeler` through the gateway
- **THEN** the gateway answers HTTP 401 and identity receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestCreateLabelerAnonymousUnauthenticated`

#### Scenario: A client-supplied principal header is ignored
- **WHEN** a buyer calls `CreateLabeler` with the headers `x-principal-scopes: admin` and `x-principal-id: admin-1`
- **THEN** the gateway answers HTTP 403 and identity receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestCreateLabelerIgnoresClientPrincipalHeaders`

#### Scenario: Identity is down
- **WHEN** identity is stopped and the seeded admin calls `CreateLabeler` through the gateway
- **THEN** the gateway answers HTTP 503 `service unavailable` and the body contains no host, port or dial text
- **VERIFIED BY**: `gateway` `internal/edge` `TestCreateLabelerUpstreamDownUnavailable`

#### Scenario: The policy entry is pinned
- **WHEN** the `adminProcedures` entry for `AccountAdminService/CreateLabeler` is read
- **THEN** its required scope is exactly `staff.manage`
- **VERIFIED BY**: `gateway` `internal/edge` `TestAdminProceduresPinnedSet`

### Requirement: The referral reward queue is routed and gated on admin at the edge

`gateway` SHALL route `ReferralService/ListHeldRewards` and `ReferralService/ResolveHeldReward` to `referral` and SHALL require `referral.view` on the first and `referral.decide` on the second before forwarding. An anonymous caller SHALL receive `unauthenticated` (HTTP 401) and a verified caller without the permission SHALL receive `permission_denied` (HTTP 403); in both cases `referral` SHALL receive no call. `ListHeldRewards` SHALL be forwarded as a read. `ResolveHeldReward` SHALL be forwarded as a write: one attempt, never retried.

#### Scenario: Referral review edge: Anonymous and buyer callers are refused
- **WHEN** a request without a token and a logged-in buyer each call both RPCs through the gateway
- **THEN** the gateway answers HTTP 401 to the first and HTTP 403 to the second, and `referral` receives no call
- **VERIFIED BY**: `edge/gateway/internal/edge/referral_review_test.go` `TestReferralReviewNeedsTheAdminScope`

#### Scenario: Referral review edge: An admin call reaches referral once
- **WHEN** an admin calls both RPCs and `referral` answers, and calls the resolve again while `referral` is unavailable
- **THEN** each request arrives unchanged with the admin's principal id, and the failed resolve arrives exactly once
- **VERIFIED BY**: `edge/gateway/internal/edge/referral_review_test.go` `TestReferralReviewForwardsTheAdminPrincipalOnce`

#### Scenario: Referral review edge: The policy entries are pinned
- **WHEN** the pinned-set test compares `adminProcedures` with the expected list
- **THEN** the list contains both procedures with their permissions
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`
