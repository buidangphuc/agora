# edge-route-policy Specification

## Purpose
Defines which RPCs `gateway` refuses to route or gates on the admin scope at the edge, how it reports upstream
failures, and which tokens and request headers it accepts, as defence in depth in front of the services' own checks.

## Requirements

### Requirement: Internal-only RPCs are not routed

`gateway` SHALL NOT route `ListingService/ReserveStock`, `ListingService/ReleaseStock`,
`ListingService/CommitReservation`, `ListingService/ReturnStock`, `VoucherService/CommitReservation`, `VoucherService/ReleaseReservation` or
`AuditService/WriteAuditEvent`. For every caller, anonymous or authenticated, they SHALL answer `unimplemented`
(HTTP 501) without contacting the upstream service. `VoucherService/ValidateAndReserve` SHALL stay routed.

#### Scenario: Internal stock and voucher saga RPCs answer 501 at the edge
- **VERIFIED BY**: `edge/gateway/internal/edge/unrouted_test.go` `TestInternalRPCsAreNotRoutedAtTheEdge`

- **WHEN** a logged-in seller calls `ReserveStock`, `ReleaseStock`, `CommitReservation` or `ReleaseReservation` through the gateway
- **THEN** each call answers HTTP 501 with code `unimplemented` and the listing's stock is unchanged

#### Scenario: Writing an audit event is not exposed at the edge
- **VERIFIED BY**: `edge/gateway/internal/edge/unrouted_test.go` `TestInternalRPCsAreNotRoutedAtTheEdge`

- **WHEN** a logged-in seller or the seeded admin calls `WriteAuditEvent` through the gateway
- **THEN** the gateway answers HTTP 501 and no audit event is stored

#### Scenario: The listing stock commit RPC answers 501 at the edge

- **WHEN** a logged-in seller, then an anonymous caller, calls `ListingService/CommitReservation` through the gateway with
  the reservation id of a buyer's live order
- **THEN** each call answers HTTP 501 with code `unimplemented` and the listing's stock is unchanged
- **VERIFIED BY**: `edge/gateway/internal/edge/unrouted_test.go` `TestInternalRPCsAreNotRoutedAtTheEdge`

#### Scenario: Goods back: Nobody returns stock through the edge

- **WHEN** a visitor and a logged-in seller call `ListingService/ReturnStock` through the gateway
- **THEN** each call answers HTTP 501 with code `unimplemented` and `listing` is not called
- **VERIFIED BY**: `edge/gateway/internal/edge/unrouted_test.go` `TestInternalRPCsAreNotRoutedAtTheEdge`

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

The gateway SHALL forward `EngagementService.HideReview` to `engagement` and SHALL list `EngagementServiceHideReviewProcedure` in `adminProcedures` with `review.hide`, so that an anonymous caller is refused with `unauthenticated` and a verified caller without it, the scope `admin` alone included, with `permission_denied` before any upstream call. The forward SHALL be a single attempt (no retry).

#### Scenario: Anonymous caller is refused at the edge
- **WHEN** an anonymous client calls HideReview through the gateway
- **THEN** the gateway returns `unauthenticated` and `engagement` receives 0 calls
- **VERIFIED BY**: `gateway` `internal/edge` `TestHideReviewAnonymousUnauthenticated`

#### Scenario: Non-admin is refused at the edge
- **WHEN** a buyer without `review.hide` calls HideReview through the gateway
- **THEN** the gateway returns `permission_denied` and `engagement` receives 0 calls
- **VERIFIED BY**: `gateway` `internal/edge` `TestHideReviewNonAdminPermissionDenied`

#### Scenario: Admin call is forwarded once
- **WHEN** a caller with `review.hide` calls HideReview through the gateway and `engagement` returns `Unavailable`
- **THEN** `engagement` receives exactly 1 call and the client gets `unavailable`
- **VERIFIED BY**: `gateway` `internal/edge` `TestHideReviewForwardedOnceNoRetry`

#### Scenario: The admin procedure set is pinned
- **WHEN** the pinned-set test compares `adminProcedures` with the expected list
- **THEN** the list holds `EngagementServiceHideReviewProcedure` with `review.hide`
- **VERIFIED BY**: `gateway` `internal/edge` `TestAdminProceduresPinned`

#### Scenario: HideReview is not left unrouted
- **WHEN** the unrouted guard enumerates EngagementService procedures
- **THEN** `HideReview` is routed by the forwarder
- **VERIFIED BY**: `gateway` `internal/edge` `TestUnroutedGuardCoversHideReview`

### Requirement: Dispute list RPCs are routed and gated at the edge

The gateway SHALL forward `EngagementService.ListOrderDisputes` to `engagement` for signed-in users, SHALL forward `EngagementService.ListDisputes` and list `EngagementServiceListDisputesProcedure` in `adminProcedures` with `dispute.view`, and SHALL pass `return_id` on `CreateDispute` and `ruling` on `ResolveDispute` through unchanged. An anonymous caller SHALL be refused with `unauthenticated` and a verified caller without `dispute.view` with `permission_denied` before any upstream call to an admin procedure.

#### Scenario: Dispute edge: Anonymous ListDisputes is refused
- **WHEN** an anonymous client calls ListDisputes through the gateway
- **THEN** the gateway returns `unauthenticated` and `engagement` receives 0 calls
- **VERIFIED BY**: `gateway` `internal/edge` `TestListDisputesAnonymousUnauthenticated`

#### Scenario: Dispute edge: Non-admin ListDisputes is refused
- **WHEN** a buyer without `dispute.view` calls ListDisputes through the gateway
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

### Requirement: The payout queue is routed and gated by the payout permissions at the edge

`gateway` SHALL route `PaymentService/ListPayouts` and `PaymentService/ResolvePayout` to payment and SHALL require `payout.view` on `ListPayouts` and `payout.decide` on `ResolvePayout` before forwarding. An anonymous caller SHALL receive `unauthenticated` (HTTP 401) and a verified caller without the permission of the call SHALL receive `permission_denied` (HTTP 403); in both cases payment SHALL receive no call. `ListPayouts` SHALL be forwarded as a read. `ResolvePayout` SHALL be forwarded as a write: one attempt, never retried, for every outcome. The gateway SHALL pass the outcome and the reasons on unchanged and SHALL check none of them; whether the payout is the caller's own is decided by payment. `PaymentService/RequestWalletPayout` SHALL NOT exist.

#### Scenario: Payout queue edge: Anonymous and seller callers are refused
- **WHEN** a request without a token and a logged-in seller each call `ListPayouts` and `ResolvePayout` through the gateway
- **THEN** the gateway answers HTTP 401 to the first and HTTP 403 to the second for both RPCs, and payment receives no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestPayoutQueueNeedsTheAdminScope`

#### Scenario: Payout queue edge: An admin call reaches payment with the admin principal
- **WHEN** a member with `payout.view` and `payout.decide` calls `ListPayouts` and `ResolvePayout` through the gateway
- **THEN** payment receives each request unchanged, the decision with its outcome and reason, with the member's principal id, and the answer passes through
- **VERIFIED BY**: `gateway` `internal/edge` `TestPayoutQueueForwardsTheAdminPrincipal`

#### Scenario: Payout queue edge: A failed resolve is not retried
- **WHEN** payment answers `unavailable` to `ResolvePayout` and, in another call, to `ListPayouts`
- **THEN** payment received exactly 1 `ResolvePayout` call, and the caller gets HTTP 503
- **VERIFIED BY**: `gateway` `internal/edge` `TestResolvePayoutIsNotRetried`

#### Scenario: Payout queue edge: The policy entries are pinned
- **WHEN** the pinned-set test compares `adminProcedures` with the expected list
- **THEN** the list contains `PaymentServiceListPayoutsProcedure` and `PaymentServiceResolvePayoutProcedure` with the scopes `payout.view` and `payout.decide`
- **VERIFIED BY**: `gateway` `internal/edge` `TestAdminProceduresPinnedSet`

### Requirement: The xu calls are routed for signed-in users and the xu report for xu.view

`gateway` SHALL route `XuService/CheckIn`, `GetMyXu` and `ListMyXuEntries` for every signed-in caller without a scope, and SHALL answer `unauthenticated` (HTTP 401) to an anonymous caller without a call to `promotion`. It SHALL require `xu.view` on `XuService/GetXuLiability` before forwarding.

#### Scenario: Xu edge: the report needs promotion.admin
- **WHEN** a caller with `admin` and `promotion.admin` only, and a caller with `xu.view`, call `GetXuLiability` through the gateway, and a signed-in user without a scope calls the other three
- **THEN** the first gets HTTP 403 and `promotion` receives no call, and each other call reaches `promotion` once
- **VERIFIED BY**: `edge/gateway/internal/edge/xu_test.go` `TestXuCallsNeedNoScopeExceptTheReport`

### Requirement: UnhideReview and ListHiddenReviews are admin-gated and forwarded at the edge
The gateway SHALL forward both RPCs to `engagement` and SHALL list `UnhideReview` with `review.hide` and `ListHiddenReviews` with `review.view` in `adminProcedures`; the scope `admin` alone SHALL open neither. `UnhideReview` SHALL be a single attempt, as `HideReview`.

#### Scenario: An admin call reaches engagement
- **WHEN** a caller with `review.hide` and `review.view` calls UnhideReview and ListHiddenReviews through the gateway
- **THEN** `engagement` receives each call, and UnhideReview once also when it answers `Unavailable`
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_edge_unhidereview_test.go` `TestUnhideAndListHiddenAreForwarded`

#### Scenario: A caller without the admin scope is refused at the edge
- **WHEN** an anonymous client and a buyer call both RPCs
- **THEN** they get `unauthenticated` and `permission_denied`, and `engagement` receives no call
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_edge_unhidereview_test.go` `TestUnhideAndListHiddenAreRefused`

### Requirement: ReplyToReview is forwarded at the edge
The gateway SHALL forward `EngagementService.ReplyToReview` to `engagement` in a single attempt with the principal of the caller. `engagement` decides who may reply.

#### Scenario: A reply reaches engagement once
- **WHEN** a signed-in seller replies through the gateway and `engagement` answers, or is unavailable
- **THEN** `engagement` receives exactly 1 call with the id of the seller
- **VERIFIED BY**: `edge/gateway/internal/edge/review_reply_test.go` `TestReplyIsForwardedOnceAsTheCaller`

#### Scenario: An unverifiable caller is refused at the edge
- **WHEN** the bearer token is not valid
- **THEN** the gateway returns `unauthenticated` and `engagement` receives no call
- **VERIFIED BY**: `edge/gateway/internal/edge/review_reply_test.go` `TestReplyWithABadTokenIsRefused`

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

### Requirement: The seller flag queue is routed and gated on admin at the edge

`gateway` SHALL route `OrderService/ListSellerCodFlags` and `OrderService/ResolveSellerCodFlag` to `order` and SHALL require the staff permission
`cod_flag.view` for the list and `cod_flag.decide` for the resolve before forwarding; `admin` opens neither. An anonymous caller SHALL receive `unauthenticated` and a verified caller without the permission `permission_denied`; in both cases
`order` SHALL receive no call. The list SHALL be forwarded as a read and the resolve as a write that is never retried.

#### Scenario: COD claims: Anonymous and seller callers are refused at the edge
- **WHEN** a request without a token and a logged-in seller call both RPCs
- **THEN** the gateway answers HTTP 401 and HTTP 403 and `order` receives no call
- **VERIFIED BY**: `edge/gateway/internal/edge/cod_flags_test.go` `TestSellerFlagsNeedTheAdminScope`

#### Scenario: COD claims: The policy entries are pinned
- **WHEN** the pinned-set test compares `adminProcedures` with the expected list
- **THEN** the list contains both procedures, with `cod_flag.view` and `cod_flag.decide`
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`

#### Scenario: COD claims: Only the list is retried
- **WHEN** `order` answers `unavailable` to both RPCs
- **THEN** the resolve reached it once and the list once per attempt
- **VERIFIED BY**: `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`

### Requirement: The payment method list is open to visitors

`gateway` SHALL route `PaymentService/ListPaymentMethods` to payment for every caller, with or without a token, and SHALL forward it as a read. The procedure SHALL NOT be in the set of admin procedures.

#### Scenario: Payment methods edge: a visitor reads the list
- **WHEN** a request without a token calls `ListPaymentMethods` through the gateway
- **THEN** the gateway answers HTTP 200 with the methods that payment returned, in the same order
- **VERIFIED BY**: `gateway` `internal/edge` `TestListPaymentMethodsIsOpenToVisitors`

#### Scenario: Payment methods edge: a failed read is tried again
- **WHEN** payment answers `unavailable` to every call and the gateway may retry 2 times
- **THEN** payment receives exactly 3 `ListPaymentMethods` calls and the caller gets HTTP 503
- **VERIFIED BY**: `gateway` `internal/edge` `TestListPaymentMethodsIsRetriedAsARead`

### Requirement: Provider callbacks have a plain route of their own

`gateway` SHALL take GET and POST at `/api/payments/callback/{provider}` from anyone, with a body of at most 64 KiB, and SHALL send the method, raw query, headers and body to `PaymentService/HandleProviderCallback` as the service principal `service-gateway` with the scope `payment.callback`. The headers `Authorization`, `Cookie`, `Connection`, `Forwarded` and `Proxy-Authorization` SHALL NOT be sent on. The answer SHALL be the status, content type and body that payment returned; an unknown provider SHALL answer 404 and every other failure 503, without its cause. The route SHALL have its own rate limit (`CALLBACK_RATE_LIMIT_RPS`, `CALLBACK_RATE_LIMIT_BURST`). `HandleProviderCallback` SHALL NOT be routed for browsers.

#### Scenario: Provider callback edge: the request reaches payment as it came
- **WHEN** a provider posts a signed query, a signature header and a body, and the request also carries a cookie, a token and principal headers
- **THEN** payment receives the query, header and body unchanged, without cookie and token, from `service-gateway`, and the provider gets the answer that payment built
- **VERIFIED BY**: `edge/gateway/internal/edge/payment_callback_test.go` `TestAProviderCallbackReachesPaymentAsItCame`

#### Scenario: Provider callback edge: the route fails closed
- **WHEN** the body is larger than 64 KiB, the provider is unknown, or payment fails
- **THEN** the answers are 413 without a call to payment, 404, and 503 without the cause
- **VERIFIED BY**: `edge/gateway/internal/edge/payment_callback_test.go` `TestAProviderCallbackFailsClosed`

#### Scenario: Provider callback edge: the route has its own limit
- **WHEN** callbacks from one address use up their limit
- **THEN** the next callback answers 429 and the same address can still use the other routes
- **VERIFIED BY**: `edge/gateway/internal/edge/payment_callback_test.go` `TestProviderCallbacksHaveTheirOwnLimit`

#### Scenario: Provider callback edge: the internal call is not routed
- **WHEN** an anonymous caller, a buyer or an admin calls `PaymentService/HandleProviderCallback` through the gateway
- **THEN** the call is not forwarded to payment
- **VERIFIED BY**: `edge/gateway/internal/edge/rpc_classification_test.go` `TestEveryContractRPCIsEitherRoutedOrInternal`

### Requirement: Provider refunds are routed and gated by the refund permissions at the edge

`gateway` SHALL route `PaymentService/ListProviderRefunds` as a read and `PaymentService/ResolveProviderRefund` as a write that is never retried. `ListProviderRefunds` SHALL need `refund.view` and `ResolveProviderRefund` `refund.decide` before forwarding.

#### Scenario: Provider refund edge: only an admin reaches payment
- **WHEN** an anonymous caller, a seller and a member with the permission call both procedures
- **THEN** the first gets 401 and the second 403 without a call to payment, and the member gets the answer of payment
- **VERIFIED BY**: `edge/gateway/internal/edge/provider_refund_test.go` `TestProviderRefundsNeedTheAdminScope`; `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`

#### Scenario: Provider refund edge: a decision is not retried
- **WHEN** payment answers `unavailable` to a decision and the gateway may retry 2 times
- **THEN** payment receives exactly 1 call and the member gets 503
- **VERIFIED BY**: `edge/gateway/internal/edge/provider_refund_test.go` `TestARefundDecisionIsNotRetried`

### Requirement: The owner RPCs of share links are routed

`gateway` SHALL route `SharingService/ListMyShareLinks` and `SharingService/DeleteShareLink` to `referral` with the verified principal and without a scope gate; `referral` checks the owner. `ListMyShareLinks` SHALL be forwarded as a read. `DeleteShareLink` SHALL be forwarded as a write: one attempt, never retried.

#### Scenario: Share link edge: The caller reaches referral with the own principal
- **WHEN** a signed-in user calls both RPCs and sends a forged `x-principal-id`
- **THEN** `referral` receives each request once with the id of the token
- **VERIFIED BY**: `edge/gateway/internal/edge/sharing_owner_test.go` `TestShareLinkOwnerCallsCarryTheVerifiedPrincipal`

#### Scenario: Share link edge: A failed delete is not retried
- **WHEN** `referral` is unavailable while a user deletes a link
- **THEN** `referral` received exactly one call and the caller gets HTTP 503
- **VERIFIED BY**: `edge/gateway/internal/edge/sharing_owner_test.go` `TestAFailedShareLinkDeleteIsNotRetried`

### Requirement: The voucher save calls are routed for signed-in users

`gateway` SHALL route `VoucherService/SaveVoucher` and `UnsaveVoucher` for every signed-in caller without a scope and send each call once. It SHALL answer `unauthenticated` (HTTP 401) to an anonymous caller without a call to `promotion`.

#### Scenario: Saved vouchers edge: Saving needs a session and no scope
- **WHEN** a visitor and a signed-in buyer without a scope call `SaveVoucher` and `UnsaveVoucher` through the gateway
- **THEN** the visitor gets HTTP 401 and `promotion` receives no call, and each call of the buyer reaches `promotion` once with the principal of the buyer
- **VERIFIED BY**: `edge/gateway/internal/edge/voucher_save_test.go` `TestSavingAVoucherNeedsASessionAndNoScope`

### Requirement: DeleteVoucher is gated on voucher.edit at the edge

`gateway` SHALL require `voucher.edit` on `VoucherService/DeleteVoucher` before forwarding and send the call once. An anonymous caller SHALL receive `unauthenticated` (HTTP 401) and a verified caller without the scope `permission_denied` (HTTP 403), and `promotion` SHALL receive no call.

#### Scenario: Voucher delete edge: The call needs voucher.edit
- **WHEN** a visitor, a token with `admin` only and a token with `voucher.edit` call `DeleteVoucher` through the gateway
- **THEN** the answers are HTTP 401, 403 and 200, and `promotion` receives one call
- **VERIFIED BY**: `edge/gateway/internal/edge/staff_policy_test.go` `TestPromotionProceduresNeedTheirStaffPermission`, `TestOldAdminScopesOpenNoPromotionProcedure`, `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`

### Requirement: Voucher and campaign procedures are gated on their staff permission at the edge

`gateway` SHALL require `voucher.edit` on `VoucherService/DeactivateVoucher`, `UpdateVoucher` and `DeleteVoucher`, `campaign.view` on `FlashSaleService/ListCampaigns`, and `campaign.edit` on `FlashSaleService/CancelCampaign` and `UpdateCampaign` before forwarding. An anonymous caller SHALL receive HTTP 401 and a verified caller without the permission HTTP 403, and `promotion` SHALL receive no call.

#### Scenario: Staff edge: Each procedure needs its permission
- **WHEN** a voucher member and a campaign member call the six procedures through the gateway
- **THEN** each is forwarded only for the member with its permission, and the other gets HTTP 403
- **VERIFIED BY**: `edge/gateway/internal/edge/staff_policy_test.go` `TestPromotionProceduresNeedTheirStaffPermission`

#### Scenario: Staff edge: Old scopes are refused
- **WHEN** a token with `admin` and `promotion.admin` only, and a request without a token, call the six procedures
- **THEN** the answers are HTTP 403 and 401, and `promotion` gets no call
- **VERIFIED BY**: `edge/gateway/internal/edge/staff_policy_test.go` `TestOldAdminScopesOpenNoPromotionProcedure`

### Requirement: StaffService is routed and gated on staff.manage at the edge

`gateway` SHALL route the five RPCs of `StaffService` to `identity` and SHALL require `staff.manage` on each. It SHALL send `CreateStaff`, `SetStaffGroups` and `CreateStaffGroup` once, without a retry.

#### Scenario: Staff edge: Only the owner reaches StaffService
- **WHEN** the owner, a voucher member and a visitor call each RPC
- **THEN** the owner is forwarded, the others get HTTP 403 and 401
- **VERIFIED BY**: `edge/gateway/internal/edge/staff_policy_test.go` `TestStaffProceduresNeedStaffManage`

#### Scenario: Staff edge: A change is not sent twice
- **WHEN** `identity` answers `UNAVAILABLE` to `CreateStaff`
- **THEN** it receives one call and the client gets the failure
- **VERIFIED BY**: `edge/gateway/internal/edge/write_once_test.go` `TestStaffChangesAreSentOnce`

### Requirement: The new staff procedures are gated on staff.manage at the edge

The edge SHALL route `GetStaff`, `UpdateStaffGroup`, `ArchiveStaffGroup`, `EndStaff`, `RestoreStaff`, `ResetStaffPassword` and `SetOwner` and SHALL refuse a caller without `staff.manage`. The six changes SHALL be sent to `identity` once and never retried.

#### Scenario: Staff edge: Gated and sent once
- **WHEN** each procedure is called by a voucher member and by the owner while `identity` is down
- **THEN** the first gets HTTP 403 with no upstream call, the second exactly one call for each change
- **VERIFIED BY**: `edge/gateway/internal/edge/staff_policy_test.go` `TestStaffProceduresNeedStaffManage`; `edge/gateway/internal/edge/write_once_test.go` `TestStaffChangesAreSentOnce`

### Requirement: ShopService is routed, and its staff procedures are gated at the edge

The edge SHALL route every RPC of `ShopService`. `ListShopsForStaff` SHALL need `shop.view` and `SetShopSuspension` `shop.suspend` at the edge. Reads SHALL be repeatable and changes SHALL be sent once.

#### Scenario: Shop edge: Gated
- **WHEN** a visitor and a voucher member call the two staff procedures
- **THEN** they get HTTP 401 and 403 with no upstream call
- **VERIFIED BY**: `edge/gateway/internal/edge/shop_test.go` `TestShopStaffProceduresAreGated`

#### Scenario: Shop edge: A visitor reads
- **WHEN** a visitor calls `GetShop` and `BatchGetShops`
- **THEN** both reach `shop` with `shop.read`, and `CreateShop` is refused by it
- **VERIFIED BY**: `edge/gateway/internal/edge/shop_test.go` `TestAVisitorReadsShops`

#### Scenario: Shop edge: No import
- **WHEN** the descriptor of `ShopService` is read
- **THEN** it has no import RPC and no import message
- **VERIFIED BY**: `contracts/platform/listing/v1/storefront_removed_test.go` `TestImportShopIsGoneFromTheContract`

### Requirement: The order procedures of staff are gated by their permission at the edge

The gateway SHALL forward `ListOrdersForStaff` only with `order.view`, `ListReturnsForStaff` only with `return.view`, `ForceFailSaga` only with `order.force_cancel`, `ListSellerCodFlags` only with `cod_flag.view`, `ResolveSellerCodFlag` only with `cod_flag.decide` and `CloseCashClaim` only with `return.decide`. The scope `admin` SHALL open none of them. Both lists SHALL be forwarded as reads. Calls that buyers and sellers share SHALL have no gate here; `order` decides.

#### Scenario: Order edge: The gate of each procedure
- **WHEN** a visitor, a seller, a token with `admin` and `order.admin`, and members with one permission each call the six procedures
- **THEN** the visitor gets HTTP 401, only the holder of the permission reaches `order`, and all others get HTTP 403
- **VERIFIED BY**: `edge/gateway/internal/edge/order_staff_policy_test.go` `TestOrderProceduresNeedTheirPermission`; `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`

#### Scenario: Order edge: Reads are repeated, changes are not
- **WHEN** `order` answers `unavailable` to both lists, the forced cancel, the flag decision and the close of a cash claim
- **THEN** the lists are tried again and the three changes reach `order` once
- **VERIFIED BY**: `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`

### Requirement: Featured products are routed at the edge

The gateway SHALL forward `ListFeaturedListings` as a read, also for visitors, and `SetFeaturedListings` as a change that is sent once. A visitor SHALL be refused on the change.

#### Scenario: Featured edge: Visitor and seller
- **WHEN** a visitor calls both, and a seller sets the list while `listing` answers `unavailable`
- **THEN** the visitor reads and gets HTTP 401 on the change, and the change of the seller reaches `listing` once
- **VERIFIED BY**: `edge/gateway/internal/edge/featured_test.go` `TestFeaturedProductsAtTheEdge`; `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`

### Requirement: The procedures of documents and accounts are gated by their permission at the edge

The gateway SHALL forward `ListKycSubmissions` only with `kyc.view`, `GetKycDocumentUrl` only with `kyc.open_document`, `ReviewKyc` only with `kyc.decide`, `ListUsers` only with `user.view` and `SetUserStatus` only with `user.set_status`. The scope `admin` SHALL open none of them, and the policy map SHALL be the only gate of these procedures. `GetVerificationStatus` SHALL have no gate here, because a user reads the own status with it.

#### Scenario: Document and account edge: The gate of each procedure
- **WHEN** a visitor, a seller, a token with `admin` only and members with one permission each call the five procedures
- **THEN** the visitor gets HTTP 401, only the holder of the permission reaches the service, and all others get HTTP 403
- **VERIFIED BY**: `edge/gateway/internal/edge/kyc_user_policy_test.go` `TestDocumentAndAccountProceduresNeedTheirPermission`; `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`

### Requirement: The edge asks for the finance permissions

The procedure policy SHALL map `ListPayouts` to `payout.view`, `ResolvePayout` to `payout.decide`, `ListProviderRefunds` to `refund.view`, `ResolveProviderRefund` to `refund.decide`, `GetXuLiability` to `xu.view`, `CreateAdjustment`, `ListAdjustments` and `ListReconciliationItems` to `wallet.adjust` and `ListSellerDebts` to `wallet.view`. Calls shared with buyers and sellers, `GetOrderStatement` among them, SHALL have no gate there.

#### Scenario: Finance edge: The pinned set
- **WHEN** the policy is read, and a principal with only `admin` and `promotion.admin` calls each of the nine
- **THEN** the set is exactly as listed and each call is refused without a call to the service
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`; `edge/gateway/internal/edge/finance_policy_test.go` `TestFinanceCallsNeedTheirPermission`

#### Scenario: Finance edge: Reading wallets does not open corrections
- **WHEN** a visitor, a member with only `wallet.view`, one with only `wallet.adjust` and a service with the name of a staff permission call the procedures of their and of the other permission
- **THEN** `wallet.view` opens `ListSellerDebts` only, `wallet.adjust` opens `CreateAdjustment`, `ListAdjustments` and `ListReconciliationItems` only, the visitor gets HTTP 401, every other refusal is HTTP 403, and no refused call reaches the service
- **VERIFIED BY**: `edge/gateway/internal/edge/finance_policy_test.go` `TestFinanceCallsNeedTheirPermission`; `edge/gateway/internal/edge/old_scopes_test.go` `TestAServiceWithAStaffNameIsRefused`

### Requirement: The moderation procedures are gated by their permission at the edge

The gateway SHALL forward `ListModerationQueue` only with `moderation.view`, `ModerateListing` only with `moderation.decide`, `ListReports` only with `report.view`, `ResolveReport` only with `report.decide`, `ListHiddenReviews` only with `review.view`, and `HideReview` and `UnhideReview` only with `review.hide`. The scope `admin` SHALL open none of them.

#### Scenario: Moderation edge: The gate of each procedure
- **WHEN** a visitor, a seller, a token with `admin` only and members with one permission each call the seven procedures
- **THEN** the visitor gets HTTP 401, only the holder of the permission reaches the service, and all others get HTTP 403
- **VERIFIED BY**: `edge/gateway/internal/edge/moderation_policy_test.go` `TestModerationProceduresNeedTheirPermission`; `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`

### Requirement: The dispute procedures of the staff are gated by their permission at the edge

The gateway SHALL forward `ListDisputes` only with `dispute.view`, and `ResolveDispute` and `OrderService/CloseDisputeHold` only with `dispute.decide`. The scope `admin` SHALL open none of them. `CloseDisputeHold` SHALL be sent once. `OrderService/OpenDisputeHold` SHALL NOT be routed.

#### Scenario: Dispute edge: The gate of each procedure
- **WHEN** a visitor, a seller, a token with `admin` only and members with one permission each call the three procedures
- **THEN** the visitor gets HTTP 401, only the holder of the permission reaches the service, all others get HTTP 403, and `OpenDisputeHold` gives HTTP 501 for each
- **VERIFIED BY**: `edge/gateway/internal/edge/customer_care_policy_test.go` `TestDisputeProceduresNeedTheirPermission`; `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`; `edge/gateway/internal/edge/rpc_classification_test.go` `TestEveryContractRPCIsEitherRoutedOrInternal`

#### Scenario: Dispute edge: The close of a hold is sent once

- **WHEN** `order` answers `UNAVAILABLE` to `CloseDisputeHold` through the gateway
- **THEN** the gateway made one attempt and passes the error on
- **VERIFIED BY**: `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`

### Requirement: The reads of undos are routed at the edge

`gateway` SHALL route `OrderService/ListOrderUndos`, `OrderService/QuoteUndo` and `OrderService/ListUndoWork` as reads that may be repeated. It SHALL have no gate of its own for them, because buyers, sellers and staff with different permissions call them; `order` decides.

#### Scenario: Undo edge: The three reads reach order with the caller

- **WHEN** a visitor, a buyer and a member with `refund.view` call the three through the gateway
- **THEN** `order` gets each call with the principal of the caller and its answer, also `PERMISSION_DENIED`, reaches the caller unchanged
- **VERIFIED BY**: `edge/gateway/internal/edge/order_undo_test.go` `TestTheReadsOfUndosReachOrderWithTheCaller`

#### Scenario: Undo edge: Only reads are repeated

- **WHEN** `order` answers `UNAVAILABLE` to the three
- **THEN** each is tried again, and the calls that change an undo still reach `order` once
- **VERIFIED BY**: `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`

### Requirement: The calls of the seller's money are routed at the edge

`gateway` SHALL route `PaymentService/CreateAdjustment` as a write with one attempt that is never retried, and `ListAdjustments`, `ListReconciliationItems`, `ListSellerDebts` and `GetOrderStatement` as reads that may be repeated. It SHALL pass requests, answers and the reasons of refusals on unchanged. It SHALL forward `GetOrderStatement` for every caller with the caller's principal; `payment` decides. It SHALL NOT write an amount, a balance or a raw user id of these calls into a log line.

#### Scenario: Seller money edge: A correction is sent once
- **WHEN** a member with `wallet.adjust` sends a correction that also settles a second item, `payment` answers it, and answers the next one `UNAVAILABLE` while the gateway may retry 2 times
- **THEN** `payment` gets each request once, unchanged and with the member's principal id, and the member gets the answer and then HTTP 503
- **VERIFIED BY**: `edge/gateway/internal/edge/seller_money_test.go` `TestACorrectionReachesPaymentUnchangedAndOnce`; `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`

#### Scenario: Seller money edge: The statement reaches payment with the caller
- **WHEN** a visitor, a buyer, a seller and a member with `payment.view` ask for the statement of an order, and `payment` answers, answers NOT_FOUND, or answers UNAUTHENTICATED
- **THEN** `payment` gets each call with the principal of the caller, and each answer and each code reaches the caller unchanged
- **VERIFIED BY**: `edge/gateway/internal/edge/seller_money_test.go` `TestTheStatementReachesPaymentWithTheCaller`

#### Scenario: Seller money edge: No call of the contract is forgotten
- **WHEN** every call of the contracts is made through the gateway by a member with every permission
- **THEN** the five calls reach `payment`, and none of them stands in the list of internal calls
- **VERIFIED BY**: `edge/gateway/internal/edge/rpc_classification_test.go` `TestEveryContractRPCIsEitherRoutedOrInternal`

#### Scenario: Seller money edge: The log holds no value of a correction
- **WHEN** a repayment succeeds, is refused with `ADJUSTMENT_BALANCE_CHANGED`, and fails because `payment` is down
- **THEN** each call has one request line with its method and code, the refusal reaches the member with its reason, and no log line holds the amount, the expected balance, the seller id or the id of the member
- **VERIFIED BY**: `edge/gateway/internal/edge/seller_money_test.go` `TestACorrectionLeavesNoValueInTheLog`

### Requirement: The seller's word about returned goods is routed once

`gateway` SHALL route `OrderService/RecordGoodsBack` for signed-in users as a write with one attempt. It SHALL have no gate of its own for it; `order` decides who the seller is.

#### Scenario: Goods back: The call reaches order once

- **WHEN** a visitor, a buyer and a seller call it through the gateway, and `order` answers `UNAVAILABLE` to the last one
- **THEN** `order` gets each call with the principal of the caller, its `PERMISSION_DENIED` reaches the caller unchanged, and the unavailable call was made once
- **VERIFIED BY**: `edge/gateway/internal/edge/order_undo_test.go` `TestGoodsBackReachesOrderOnce`, `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`
