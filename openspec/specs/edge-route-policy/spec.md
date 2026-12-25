# edge-route-policy Specification

## Purpose
Defines which RPCs `gateway` refuses to route or gates on the admin scope at the edge, how it reports upstream
failures, and which tokens and request headers it accepts, as defence in depth in front of the services' own checks.

## Requirements

### Requirement: Internal-only RPCs are not routed

`gateway` SHALL NOT route `ListingService/ReserveStock`, `ListingService/ReleaseStock`,
`ListingService/CommitReservation`, `VoucherService/CommitReservation`, `VoucherService/ReleaseReservation` or
`AuditService/WriteAuditEvent`. For every caller, anonymous or authenticated, they SHALL answer `unimplemented`
(HTTP 501) without contacting the upstream service. `VoucherService/ValidateAndReserve` SHALL stay routed.

#### Scenario: Internal stock and voucher saga RPCs answer 501 at the edge

- **WHEN** a logged-in seller calls `ReserveStock`, `ReleaseStock`, `CommitReservation` or `ReleaseReservation` through the gateway
- **THEN** each call answers HTTP 501 with code `unimplemented` and the listing's stock is unchanged

#### Scenario: Writing an audit event is not exposed at the edge

- **WHEN** a logged-in seller or the seeded admin calls `WriteAuditEvent` through the gateway
- **THEN** the gateway answers HTTP 501 and no audit event is stored

#### Scenario: The listing stock commit RPC answers 501 at the edge

- **WHEN** a logged-in seller, then an anonymous caller, calls `ListingService/CommitReservation` through the gateway with
  the reservation id of a buyer's live order
- **THEN** each call answers HTTP 501 with code `unimplemented` and the listing's stock is unchanged
- **VERIFIED BY**: `edge/gateway/internal/edge/unrouted_test.go` `TestInternalRPCsAreNotRoutedAtTheEdge`

### Requirement: Admin-only RPCs are gated at the edge

`gateway` SHALL require the scope `admin` on `VerificationService/ReviewKyc`, `EngagementService/ResolveDispute`,
`AuditService/QueryAuditLog`, `OrderService/ForceFailSaga` and
`AnalyticsQueryService/GetTrackingQualityReport` and
`AnalyticsQueryService/GetRecommendationPerformance` before forwarding. An anonymous caller SHALL receive
`unauthenticated` (HTTP 401). A verified caller without `admin` SHALL receive `permission_denied` (HTTP 403).

#### Scenario: Anonymous call to an admin-only RPC

- **WHEN** an anonymous client calls `QueryAuditLog`, `ReviewKyc` or `ResolveDispute` through the gateway
- **THEN** the gateway answers HTTP 401

#### Scenario: Buyer call to an admin-only RPC

- **WHEN** a logged-in buyer calls `QueryAuditLog`, `ReviewKyc` or `ResolveDispute` through the gateway
- **THEN** the gateway answers HTTP 403

#### Scenario: Admin may query the audit log

- **WHEN** the seeded admin calls `QueryAuditLog` through the gateway
- **THEN** the request succeeds with an events list

#### Scenario: A buyer cannot force-fail their own order

- **WHEN** a buyer calls `ForceFailSaga` through the gateway on their own `Pending` order
- **THEN** the gateway answers HTTP 403 and the order is still `Pending` with its stock still held
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_test.go` `TestOrderHandler_ForceFailSaga_AdminOnly`

### Requirement: Upstream failures are reported without internal detail

When an upstream service fails with an internal or unknown error, the gateway SHALL answer with the message
`internal error`. When the upstream refuses the connection, it SHALL answer `unavailable` (HTTP 503) with the message
`service unavailable`. When the gateway gives up waiting for the upstream, it SHALL answer `deadline_exceeded`
(HTTP 504) with the message `upstream timed out`. Neither response SHALL contain the upstream's error text, addresses or driver messages. The
gateway SHALL log the original error with the request id.

#### Scenario: An unreachable upstream is reported without internal detail

- **WHEN** `audit` is stopped and the seeded admin calls `QueryAuditLog` through the gateway
- **THEN** the gateway answers HTTP 503 `service unavailable` or HTTP 504 `upstream timed out`, and the body contains no host, port, dial or load-balancer text
- **VERIFIED BY**: `edge/gateway/internal/edge/sanitize_test.go` `TestUpstreamErrorMessagesAreSanitisedAtTheEdge`

### Requirement: Tokens must carry an expiry and a subject

The gateway SHALL reject a bearer token that verifies against the JWKS but has no `exp` claim or an empty `sub`. It
SHALL answer `unauthenticated` (HTTP 401).

#### Scenario: A signed token without an expiry is rejected

- **WHEN** a client calls an authenticated RPC with a token signed by the identity key that has no `exp` claim
- **THEN** the gateway answers HTTP 401
- **VERIFIED BY**: `edge/gateway/internal/token/token_test.go` `TestVerifierRequiresExpAndSub`, `edge/gateway/internal/edge/edge_residuals_test.go` `TestStreamInvalidTokenIsUnauthenticatedWithNoUpstreamCall`

#### Scenario: A signed token without a subject is rejected

- **WHEN** a client calls an authenticated RPC with a token signed by the identity key whose `sub` is empty
- **THEN** the gateway answers HTTP 401
- **VERIFIED BY**: `edge/gateway/internal/token/token_test.go` `TestVerifierRequiresExpAndSub`, `edge/gateway/internal/edge/edge_residuals_test.go` `TestStreamInvalidTokenIsUnauthenticatedWithNoUpstreamCall`

### Requirement: Request correlation and idempotency headers are validated

The gateway SHALL accept a client `X-Request-Id` only if it matches `^[A-Za-z0-9._-]{1,64}$`. Otherwise it SHALL
generate a fresh id. Either way it SHALL echo the id it used in the response header `X-Request-Id`. On `CreateOrder`,
an `Idempotency-Key` header that is not a single printable-ASCII value of 1 to 255 bytes SHALL be rejected with
`invalid_argument` (HTTP 400).

#### Scenario: A well-formed request id is echoed

- **WHEN** a client sends `X-Request-Id: e2e-req.42` on an RPC
- **THEN** the response header `X-Request-Id` is `e2e-req.42`
- **VERIFIED BY**: `edge/gateway/internal/edge/headers_test.go` `TestRequestIDIsValidatedBeforeForwarding`

#### Scenario: A malformed request id is replaced

- **WHEN** a client sends an `X-Request-Id` containing spaces and angle brackets
- **THEN** the response header `X-Request-Id` is a different, well-formed id
- **VERIFIED BY**: `edge/gateway/internal/edge/headers_test.go` `TestRequestIDIsValidatedBeforeForwarding`

#### Scenario: A malformed idempotency key is rejected

- **WHEN** a logged-in buyer calls `CreateOrder` with an `Idempotency-Key` longer than 255 bytes
- **THEN** the gateway answers HTTP 400
- **VERIFIED BY**: `edge/gateway/internal/edge/headers_test.go` `TestIdempotencyKeyForwardedAndValidated`

### Requirement: HideReview is admin-gated and forwarded at the edge

The gateway SHALL forward `EngagementService.HideReview` to `engagement` and SHALL list `EngagementServiceHideReviewProcedure` in `adminProcedures`, so that an anonymous caller is refused with `unauthenticated` and a verified caller without the `admin` scope with `permission_denied` before any upstream call. The forward SHALL be a single attempt (no retry).

#### Scenario: Anonymous caller is refused at the edge
- **WHEN** an anonymous client calls HideReview through the gateway
- **THEN** the gateway returns `unauthenticated` and `engagement` receives 0 calls
- **VERIFIED BY**: `gateway` `internal/edge` `TestHideReviewAnonymousUnauthenticated`

#### Scenario: Non-admin is refused at the edge
- **WHEN** a buyer without the `admin` scope calls HideReview through the gateway
- **THEN** the gateway returns `permission_denied` and `engagement` receives 0 calls
- **VERIFIED BY**: `gateway` `internal/edge` `TestHideReviewNonAdminPermissionDenied`

#### Scenario: Admin call is forwarded once
- **WHEN** an admin calls HideReview through the gateway and `engagement` returns `Unavailable`
- **THEN** `engagement` receives exactly 1 call and the client gets `unavailable`
- **VERIFIED BY**: `gateway` `internal/edge` `TestHideReviewForwardedOnceNoRetry`

#### Scenario: The admin procedure set is pinned
- **WHEN** the pinned-set test compares `adminProcedures` with the expected list
- **THEN** the list contains the existing 7 procedures plus `EngagementServiceHideReviewProcedure` and nothing else
- **VERIFIED BY**: `gateway` `internal/edge` `TestAdminProceduresPinned`

#### Scenario: HideReview is not left unrouted
- **WHEN** the unrouted guard enumerates EngagementService procedures
- **THEN** `HideReview` is routed by the forwarder
- **VERIFIED BY**: `gateway` `internal/edge` `TestUnroutedGuardCoversHideReview`

### Requirement: Dispute list RPCs are routed and gated at the edge

The gateway SHALL forward `EngagementService.ListOrderDisputes` to `engagement` for signed-in users, SHALL forward `EngagementService.ListDisputes` and list `EngagementServiceListDisputesProcedure` in `adminProcedures`, and SHALL pass `return_id` on `CreateDispute` and `ruling` on `ResolveDispute` through unchanged. An anonymous caller SHALL be refused with `unauthenticated` and a verified caller without the `admin` scope with `permission_denied` before any upstream call to an admin procedure.

#### Scenario: Dispute edge: Anonymous ListDisputes is refused
- **WHEN** an anonymous client calls ListDisputes through the gateway
- **THEN** the gateway returns `unauthenticated` and `engagement` receives 0 calls
- **VERIFIED BY**: `gateway` `internal/edge` `TestListDisputesAnonymousUnauthenticated`

#### Scenario: Dispute edge: Non-admin ListDisputes is refused
- **WHEN** a buyer without the `admin` scope calls ListDisputes through the gateway
- **THEN** the gateway returns `permission_denied` and `engagement` receives 0 calls
- **VERIFIED BY**: `gateway` `internal/edge` `TestListDisputesNonAdminPermissionDenied`

#### Scenario: Dispute edge: Admin ListDisputes is forwarded once
- **WHEN** an admin calls ListDisputes through the gateway and `engagement` returns `Unavailable`
- **THEN** `engagement` receives exactly 1 call and the client gets `unavailable`
- **VERIFIED BY**: `gateway` `internal/edge` `TestListDisputesForwardedOnceNoRetry`

#### Scenario: Dispute edge: ListOrderDisputes carries the caller's principal
- **WHEN** a signed-in buyer calls ListOrderDisputes through the gateway
- **THEN** `engagement` receives 1 call with the buyer's principal and the request's order_id, and the response is returned unchanged
- **VERIFIED BY**: `gateway` `internal/edge` `TestListOrderDisputesForwardsPrincipal`

#### Scenario: Dispute edge: Anonymous ListOrderDisputes is refused
- **WHEN** an anonymous client calls ListOrderDisputes through the gateway
- **THEN** the client gets `unauthenticated`
- **VERIFIED BY**: `gateway` `internal/edge` `TestListOrderDisputesAnonymousUnauthenticated`

#### Scenario: Dispute edge: return_id and ruling pass through
- **WHEN** a buyer calls CreateDispute with return_id "r-1" and an admin calls ResolveDispute with ruling BUYER_FAVOUR through the gateway
- **THEN** `engagement` receives return_id "r-1" in the first call and ruling BUYER_FAVOUR in the second
- **VERIFIED BY**: `gateway` `internal/edge` `TestDisputeFieldsPassThrough`

#### Scenario: Dispute edge: The admin procedure set is pinned
- **WHEN** the pinned-set test compares `adminProcedures` with the expected list
- **THEN** the list equals the set merged before this slice plus `EngagementServiceListDisputesProcedure` and nothing else
- **VERIFIED BY**: `gateway` `internal/edge` `TestAdminProceduresPinnedSet`

#### Scenario: Dispute edge: The new RPCs are not left unrouted
- **WHEN** the unrouted guard enumerates EngagementService procedures
- **THEN** `ListOrderDisputes` and `ListDisputes` are routed by the forwarder
- **VERIFIED BY**: `gateway` `internal/edge` `TestUnroutedGuardCoversDisputeLists`

### Requirement: Promotion admin procedures are gated on promotion.admin at the edge

`gateway` SHALL require the scope `promotion.admin` on `VoucherService/DeactivateVoucher`,
`VoucherService/UpdateVoucher`, `FlashSaleService/ListCampaigns`, `FlashSaleService/CancelCampaign` and
`FlashSaleService/UpdateCampaign` before forwarding. An anonymous caller SHALL receive `unauthenticated` (HTTP 401). A
verified caller without `promotion.admin`, including a token that carries `admin` only, SHALL receive
`permission_denied` (HTTP 403) and `promotion` SHALL receive no call.

#### Scenario: Promotion admin edge: a token with admin but without promotion.admin is refused

- **WHEN** a caller whose token carries `admin` but not `promotion.admin` calls `ListCampaigns` and `DeactivateVoucher` through the gateway
- **THEN** the gateway answers HTTP 403 to both calls
- **VERIFIED BY**: `gateway` `internal/edge` `TestPromotionAdminProceduresNeedPromotionAdmin`

#### Scenario: Promotion admin edge: an anonymous caller is refused

- **WHEN** a request without a token calls `CancelCampaign` through the gateway
- **THEN** the gateway answers HTTP 401
- **VERIFIED BY**: `edge/gateway/internal/edge/promotion_admin_scope_test.go` `TestPromotionAdminProceduresAnonymousUnauthenticated`

#### Scenario: Promotion admin edge: the seeded admin lists campaigns

- **WHEN** the seeded admin calls `ListCampaigns` through the gateway
- **THEN** the request succeeds with a campaigns list

### Requirement: Eval labelling procedures are gated on eval.label at the edge

`gateway` SHALL route `LabelingService/NextTask` and `LabelingService/SubmitLabel` to `eval` and SHALL require the scope `eval.label` before forwarding. An anonymous caller SHALL receive `unauthenticated` (HTTP 401). A verified caller without `eval.label`, including a buyer or seller, SHALL receive `permission_denied` (HTTP 403) and `eval` SHALL receive no call. For an allowed caller the gateway SHALL forward the resolved principal id, type and scopes as trusted metadata, and SHALL NOT forward a principal supplied by the client in request headers.

#### Scenario: A labeler gets a task through the gateway
- **WHEN** a logged-in `labeler` calls `NextTask` through the gateway
- **THEN** the gateway answers HTTP 200 with a task and `eval` received the labeler's principal id and the scope `eval.label`
- **VERIFIED BY**: `gateway` `internal/edge` `TestLabelingForwardsPrincipal`

#### Scenario: An anonymous caller is refused a task
- **WHEN** a request without a token calls `NextTask` through the gateway
- **THEN** the gateway answers HTTP 401 and `eval` receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestEvalProceduresAnonymousUnauthenticated`

#### Scenario: A buyer without eval.label is refused
- **WHEN** a logged-in buyer calls `NextTask` and `SubmitLabel` through the gateway
- **THEN** the gateway answers HTTP 403 to both calls and `eval` receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestEvalProceduresNeedScope`

#### Scenario: A client-supplied principal header is ignored
- **WHEN** a buyer sends `NextTask` with the headers `x-principal-scopes: eval.label` and `x-principal-id: labeler-1`
- **THEN** the gateway answers HTTP 403 and `eval` receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestEvalProceduresIgnoreClientPrincipalHeaders`

#### Scenario: A client cannot claim a service principal on an allowed call
- **WHEN** a logged-in `labeler` calls `NextTask` with the headers `x-principal-id: service-eval-synth`, `x-principal-type: service` and `x-principal-scopes: ai:use,eval.run`
- **THEN** the gateway answers HTTP 200 and `eval` received the labeler's own principal id, type `user` and scopes from the verified token, and no value from the client headers
- **VERIFIED BY**: `gateway` `internal/edge` `TestEvalProceduresOverwriteClientPrincipal`

#### Scenario: A label submission is not retried
- **WHEN** `eval` answers `unavailable` to `SubmitLabel` through the gateway
- **THEN** the gateway calls `eval` exactly once and answers HTTP 503
- **VERIFIED BY**: `gateway` `internal/edge` `TestSubmitLabelNotRetried`

### Requirement: Eval admin procedures are gated on eval.admin at the edge

`gateway` SHALL route `EvalAdminService/CreateBatch`, `GetBatchReport`, `ListLabelerStats`, `GetJudgeAgreement`, `ListReviewItems` and `ResolveReviewItem` to `eval` and SHALL require the scope `eval.admin` before forwarding. An anonymous caller SHALL receive `unauthenticated` (HTTP 401). A verified caller without `eval.admin`, including a caller holding only `eval.label`, SHALL receive `permission_denied` (HTTP 403) and `eval` SHALL receive no call.

#### Scenario: The seeded admin creates a batch
- **WHEN** the seeded admin calls `CreateBatch` through the gateway
- **THEN** the gateway answers HTTP 200 with a batch id and `eval` received the admin's principal id and the scope `eval.admin`
- **VERIFIED BY**: `gateway` `internal/edge` `TestEvalAdminForwardsPrincipal`

#### Scenario: A labeler cannot call an admin procedure
- **WHEN** a logged-in `labeler` (scope `eval.label` only) calls `CreateBatch`, `ListLabelerStats` and `GetJudgeAgreement` through the gateway
- **THEN** the gateway answers HTTP 403 to all three calls and `eval` receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestEvalProceduresNeedScope`

#### Scenario: An anonymous caller is refused an admin procedure
- **WHEN** a request without a token calls `ListReviewItems` through the gateway
- **THEN** the gateway answers HTTP 401 and `eval` receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestEvalProceduresAnonymousUnauthenticated`

#### Scenario: The policy set is pinned
- **WHEN** the keys of `adminProcedures` that name an eval service are listed
- **THEN** the list is exactly `NextTask` and `SubmitLabel` (eval.label), the six `EvalAdminService` procedures above (eval.admin) and `RecordAssistantFeedback` (ai:use), and `RecordEvalRun` is absent
- **VERIFIED BY**: `gateway` `internal/edge` `TestAdminProceduresSetPinned`

### Requirement: RecordEvalRun is not routed at the edge

`gateway` SHALL NOT route `EvalAdminService/RecordEvalRun`. For every caller, anonymous or authenticated, including one holding `eval.admin`, it SHALL answer `unimplemented` (HTTP 501) without contacting `eval`. Only `service-ai` (scope `eval.run`) calling `eval` directly over internal gRPC, not through the gateway, can record an L1 run. For every routed eval call the gateway SHALL overwrite any client-supplied principal metadata (id, type, scopes) with values resolved from the verified token, so no external caller can act as `service-eval-synth` or `service-ai`.

#### Scenario: The admin cannot record an eval run through the gateway
- **WHEN** the seeded admin, then an anonymous caller, calls `RecordEvalRun` through the gateway
- **THEN** each call answers HTTP 501 with code `unimplemented` and no L1 run is stored
- **VERIFIED BY**: `gateway` `internal/edge` `TestRecordEvalRunNotRouted`

#### Scenario: A client claiming service-ai cannot record an eval run
- **WHEN** an external caller sends `RecordEvalRun` with the headers `x-principal-id: service-ai` and `x-principal-scopes: eval.run`, with and without a token
- **THEN** each call answers HTTP 501 `unimplemented` and `eval` receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestRecordEvalRunForgedServicePrincipalNotRouted`

#### Scenario: A client claiming service-eval-synth cannot record feedback as that principal
- **WHEN** an anonymous caller sends `RecordAssistantFeedback` with the headers `x-principal-id: service-eval-synth` and `x-principal-scopes: ai:use`
- **THEN** the gateway answers HTTP 401 and `eval` receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestEvalProceduresAnonymousUnauthenticated`

### Requirement: Assistant feedback is gated on ai:use at the edge

`gateway` SHALL route `FeedbackService/RecordAssistantFeedback` to `eval` and SHALL require the scope `ai:use` before forwarding. An anonymous caller SHALL receive `unauthenticated` (HTTP 401). A verified caller without `ai:use` SHALL receive `permission_denied` (HTTP 403) and `eval` SHALL receive no call. The gateway SHALL NOT check analytics consent; `eval` does. The call is a write and SHALL NOT be retried.

#### Scenario: A buyer records thumbs through the gateway
- **WHEN** a logged-in buyer holding `ai:use` calls `RecordAssistantFeedback` with a `request_id` and `helpful=true` through the gateway
- **THEN** the gateway answers HTTP 200 and `eval` received the buyer's principal id and the scope `ai:use`
- **VERIFIED BY**: `gateway` `internal/edge` `TestFeedbackForwardsPrincipal`

#### Scenario: An anonymous caller is refused
- **WHEN** a request without a token calls `RecordAssistantFeedback` through the gateway
- **THEN** the gateway answers HTTP 401 and `eval` receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestEvalProceduresAnonymousUnauthenticated`

#### Scenario: A token without ai:use is refused
- **WHEN** a verified caller whose token lacks `ai:use` calls `RecordAssistantFeedback` through the gateway
- **THEN** the gateway answers HTTP 403 and `eval` receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestEvalProceduresNeedScope`

#### Scenario: A labeler token cannot record buyer feedback
- **WHEN** a logged-in `labeler` whose scopes are `eval.label` only calls `RecordAssistantFeedback` through the gateway
- **THEN** the gateway answers HTTP 403
- **VERIFIED BY**: `gateway` `internal/edge` `TestEvalProceduresNeedScope`

### Requirement: Eval upstream failures are reported without internal detail

When `eval` refuses the connection or is stopped, the gateway SHALL answer an eval RPC with `unavailable` (HTTP 503) and the message `service unavailable`; when it gives up waiting it SHALL answer `deadline_exceeded` (HTTP 504). The body SHALL NOT contain a host, port or dial text. An `eval` outage SHALL NOT change the answer of any non-eval route.

#### Scenario: eval is down
- **WHEN** `eval` is stopped and the seeded admin calls `ListReviewItems` through the gateway
- **THEN** the gateway answers HTTP 503 `service unavailable` or HTTP 504 `upstream timed out`, and the body contains no host, port or dial text
- **VERIFIED BY**: `gateway` `internal/edge` `TestEvalUpstreamDownUnavailable`

#### Scenario: Other routes keep working while eval is down
- **WHEN** `eval` is stopped and an anonymous client calls a public search RPC through the gateway
- **THEN** the gateway answers HTTP 200
- **VERIFIED BY**: `edge/gateway/internal/app/run_test.go` `TestOtherRoutesAnswerWhileEvalIsDown`

### Requirement: AccountAdminService.CreateLabeler is routed and gated on admin at the edge

`gateway` SHALL route `AccountAdminService/CreateLabeler` to identity through a forwarder in the existing AccountAdmin forwarding file and SHALL require the scope `admin` before forwarding, the same gate as the other admin-only AccountAdmin RPCs. The gateway SHALL forward the resolved principal as trusted metadata exactly as for the other routes and SHALL NOT forward a principal supplied by the client. The response fields `user_id` and `one_time_password` SHALL pass through unchanged. The gateway SHALL NOT log the request or response body, and in particular SHALL NOT log `one_time_password`. An anonymous caller SHALL receive `unauthenticated` (HTTP 401); a verified caller without `admin`, including buyer, seller and labeler, SHALL receive `permission_denied` (HTTP 403) and identity SHALL receive no call. When identity is stopped the gateway SHALL answer `unavailable` (HTTP 503) without host, port or dial text.

#### Scenario: An admin creates a labeler through the gateway
- **WHEN** the seeded admin calls `CreateLabeler` with username `labeler.one` through the gateway
- **THEN** the gateway answers HTTP 200, the body carries the `user_id` and `one_time_password` returned by identity unchanged, and identity received the admin's principal id and the scope `admin`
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
- **THEN** its required scope is exactly `admin`
- **VERIFIED BY**: `gateway` `internal/edge` `TestAdminProceduresSetPinned`

### Requirement: The payout queue is routed and gated on admin at the edge

`gateway` SHALL route `PaymentService/ListPayouts` and `PaymentService/ResolvePayout` to payment and SHALL require the scope `admin` on both before forwarding. An anonymous caller SHALL receive `unauthenticated` (HTTP 401) and a verified caller without `admin` SHALL receive `permission_denied` (HTTP 403); in both cases payment SHALL receive no call. `ListPayouts` SHALL be forwarded as a read. `ResolvePayout` SHALL be forwarded as a write: one attempt, never retried. `PaymentService/RequestWalletPayout` SHALL NOT exist.

#### Scenario: Payout queue edge: Anonymous and seller callers are refused
- **WHEN** a request without a token and a logged-in seller each call `ListPayouts` and `ResolvePayout` through the gateway
- **THEN** the gateway answers HTTP 401 to the first and HTTP 403 to the second for both RPCs, and payment receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestPayoutQueueNeedsTheAdminScope`

#### Scenario: Payout queue edge: An admin call reaches payment with the admin principal
- **WHEN** an admin calls `ListPayouts` and `ResolvePayout` through the gateway
- **THEN** payment receives each request unchanged with the admin's principal id and the answer passes through
- **VERIFIED BY**: `gateway` `internal/edge` `TestPayoutQueueForwardsTheAdminPrincipal`

#### Scenario: Payout queue edge: A failed resolve is not retried
- **WHEN** payment answers `unavailable` to `ResolvePayout` and, in another call, to `ListPayouts`
- **THEN** payment received exactly 1 `ResolvePayout` call, and the caller gets HTTP 503
- **VERIFIED BY**: `gateway` `internal/edge` `TestResolvePayoutIsNotRetried`

#### Scenario: Payout queue edge: The policy entries are pinned
- **WHEN** the pinned-set test compares `adminProcedures` with the expected list
- **THEN** the list contains `PaymentServiceListPayoutsProcedure` and `PaymentServiceResolvePayoutProcedure` with the scope `admin`
- **VERIFIED BY**: `gateway` `internal/edge` `TestAdminProceduresPinnedSet`

### Requirement: The xu calls are routed for signed-in users and the xu report for promotion.admin

`gateway` SHALL route `XuService/CheckIn`, `GetMyXu` and `ListMyXuEntries` for every signed-in caller without a scope, and SHALL answer `unauthenticated` (HTTP 401) to an anonymous caller without a call to `promotion`. It SHALL require `promotion.admin` on `XuService/GetXuLiability` before forwarding.

#### Scenario: Xu edge: the report needs promotion.admin
- **WHEN** a caller with `admin` only, and a caller with `admin` and `promotion.admin`, call `GetXuLiability` through the gateway, and a signed-in user without a scope calls the other three
- **THEN** the first gets HTTP 403 and `promotion` receives no call, and each other call reaches `promotion` once
- **VERIFIED BY**: `edge/gateway/internal/edge/xu_test.go` `TestXuCallsNeedNoScopeExceptTheReport`
