## ADDED Requirements

### Requirement: Eval labelling procedures are gated on eval.label at the edge

`team-gateway` SHALL route `LabelingService/NextTask` and `LabelingService/SubmitLabel` to team-eval and SHALL require the scope `eval.label` before forwarding. An anonymous caller SHALL receive `unauthenticated` (HTTP 401). A verified caller without `eval.label`, including a buyer or seller, SHALL receive `permission_denied` (HTTP 403) and team-eval SHALL receive no call. For an allowed caller the gateway SHALL forward the resolved principal id, type and scopes as trusted metadata, and SHALL NOT forward a principal supplied by the client in request headers.

#### Scenario: A labeler gets a task through the gateway
- **WHEN** a logged-in `labeler` calls `NextTask` through the gateway
- **THEN** the gateway answers HTTP 200 with a task and team-eval received the labeler's principal id and the scope `eval.label`
- **VERIFIED BY**: team-gateway `internal/edge` `TestLabelingForwardsPrincipal`

#### Scenario: An anonymous caller is refused a task
- **WHEN** a request without a token calls `NextTask` through the gateway
- **THEN** the gateway answers HTTP 401 and team-eval receives no call
- **VERIFIED BY**: team-gateway `internal/edge` `TestEvalProceduresAnonymousUnauthenticated`

#### Scenario: A buyer without eval.label is refused
- **WHEN** a logged-in buyer calls `NextTask` and `SubmitLabel` through the gateway
- **THEN** the gateway answers HTTP 403 to both calls and team-eval receives no call
- **VERIFIED BY**: team-gateway `internal/edge` `TestEvalProceduresNeedScope`

#### Scenario: A client-supplied principal header is ignored
- **WHEN** a buyer sends `NextTask` with the headers `x-principal-scopes: eval.label` and `x-principal-id: labeler-1`
- **THEN** the gateway answers HTTP 403 and team-eval receives no call
- **VERIFIED BY**: team-gateway `internal/edge` `TestEvalProceduresIgnoreClientPrincipalHeaders`

#### Scenario: A client cannot claim a service principal on an allowed call
- **WHEN** a logged-in `labeler` calls `NextTask` with the headers `x-principal-id: service-eval-synth`, `x-principal-type: service` and `x-principal-scopes: ai:use,eval.run`
- **THEN** the gateway answers HTTP 200 and team-eval received the labeler's own principal id, type `user` and scopes from the verified token, and no value from the client headers
- **VERIFIED BY**: team-gateway `internal/edge` `TestEvalProceduresOverwriteClientPrincipal`

#### Scenario: A label submission is not retried
- **WHEN** team-eval answers `unavailable` to `SubmitLabel` through the gateway
- **THEN** the gateway calls team-eval exactly once and answers HTTP 503
- **VERIFIED BY**: team-gateway `internal/edge` `TestSubmitLabelNotRetried`

### Requirement: Eval admin procedures are gated on eval.admin at the edge

`team-gateway` SHALL route `EvalAdminService/CreateBatch`, `GetBatchReport`, `ListLabelerStats`, `GetJudgeAgreement`, `ListReviewItems` and `ResolveReviewItem` to team-eval and SHALL require the scope `eval.admin` before forwarding. An anonymous caller SHALL receive `unauthenticated` (HTTP 401). A verified caller without `eval.admin`, including a caller holding only `eval.label`, SHALL receive `permission_denied` (HTTP 403) and team-eval SHALL receive no call.

#### Scenario: The seeded admin creates a batch
- **WHEN** the seeded admin calls `CreateBatch` through the gateway
- **THEN** the gateway answers HTTP 200 with a batch id and team-eval received the admin's principal id and the scope `eval.admin`
- **VERIFIED BY**: team-gateway `internal/edge` `TestEvalAdminForwardsPrincipal`

#### Scenario: A labeler cannot call an admin procedure
- **WHEN** a logged-in `labeler` (scope `eval.label` only) calls `CreateBatch`, `ListLabelerStats` and `GetJudgeAgreement` through the gateway
- **THEN** the gateway answers HTTP 403 to all three calls and team-eval receives no call
- **VERIFIED BY**: team-gateway `internal/edge` `TestEvalProceduresNeedScope`

#### Scenario: An anonymous caller is refused an admin procedure
- **WHEN** a request without a token calls `ListReviewItems` through the gateway
- **THEN** the gateway answers HTTP 401 and team-eval receives no call
- **VERIFIED BY**: team-gateway `internal/edge` `TestEvalProceduresAnonymousUnauthenticated`

#### Scenario: The policy set is pinned
- **WHEN** the keys of `adminProcedures` that name an eval service are listed
- **THEN** the list is exactly `NextTask` and `SubmitLabel` (eval.label), the six `EvalAdminService` procedures above (eval.admin) and `RecordAssistantFeedback` (ai:use), and `RecordEvalRun` is absent
- **VERIFIED BY**: team-gateway `internal/edge` `TestAdminProceduresSetPinned`

### Requirement: RecordEvalRun is not routed at the edge

`team-gateway` SHALL NOT route `EvalAdminService/RecordEvalRun`. For every caller, anonymous or authenticated, including one holding `eval.admin`, it SHALL answer `unimplemented` (HTTP 501) without contacting team-eval. Only `service-team-ai` (scope `eval.run`) calling team-eval directly over internal gRPC, not through the gateway, can record an L1 run. For every routed eval call the gateway SHALL overwrite any client-supplied principal metadata (id, type, scopes) with values resolved from the verified token, so no external caller can act as `service-eval-synth` or `service-team-ai`.

#### Scenario: The admin cannot record an eval run through the gateway
- **WHEN** the seeded admin, then an anonymous caller, calls `RecordEvalRun` through the gateway
- **THEN** each call answers HTTP 501 with code `unimplemented` and no L1 run is stored
- **VERIFIED BY**: team-gateway `internal/edge` `TestRecordEvalRunNotRouted`

#### Scenario: A client claiming service-team-ai cannot record an eval run
- **WHEN** an external caller sends `RecordEvalRun` with the headers `x-principal-id: service-team-ai` and `x-principal-scopes: eval.run`, with and without a token
- **THEN** each call answers HTTP 501 `unimplemented` and team-eval receives no call
- **VERIFIED BY**: team-gateway `internal/edge` `TestRecordEvalRunForgedServicePrincipalNotRouted`

#### Scenario: A client claiming service-eval-synth cannot record feedback as that principal
- **WHEN** an anonymous caller sends `RecordAssistantFeedback` with the headers `x-principal-id: service-eval-synth` and `x-principal-scopes: ai:use`
- **THEN** the gateway answers HTTP 401 and team-eval receives no call
- **VERIFIED BY**: team-gateway `internal/edge` `TestEvalProceduresAnonymousUnauthenticated`

### Requirement: Assistant feedback is gated on ai:use at the edge

`team-gateway` SHALL route `FeedbackService/RecordAssistantFeedback` to team-eval and SHALL require the scope `ai:use` before forwarding. An anonymous caller SHALL receive `unauthenticated` (HTTP 401). A verified caller without `ai:use` SHALL receive `permission_denied` (HTTP 403) and team-eval SHALL receive no call. The gateway SHALL NOT check analytics consent; team-eval does. The call is a write and SHALL NOT be retried.

#### Scenario: A buyer records thumbs through the gateway
- **WHEN** a logged-in buyer holding `ai:use` calls `RecordAssistantFeedback` with a `request_id` and `helpful=true` through the gateway
- **THEN** the gateway answers HTTP 200 and team-eval received the buyer's principal id and the scope `ai:use`
- **VERIFIED BY**: team-gateway `internal/edge` `TestFeedbackForwardsPrincipal`

#### Scenario: An anonymous caller is refused
- **WHEN** a request without a token calls `RecordAssistantFeedback` through the gateway
- **THEN** the gateway answers HTTP 401 and team-eval receives no call
- **VERIFIED BY**: team-gateway `internal/edge` `TestEvalProceduresAnonymousUnauthenticated`

#### Scenario: A token without ai:use is refused
- **WHEN** a verified caller whose token lacks `ai:use` calls `RecordAssistantFeedback` through the gateway
- **THEN** the gateway answers HTTP 403 and team-eval receives no call
- **VERIFIED BY**: team-gateway `internal/edge` `TestEvalProceduresNeedScope`

#### Scenario: A labeler token cannot record buyer feedback
- **WHEN** a logged-in `labeler` whose scopes are `eval.label` only calls `RecordAssistantFeedback` through the gateway
- **THEN** the gateway answers HTTP 403
- **VERIFIED BY**: team-gateway `internal/edge` `TestEvalProceduresNeedScope`

### Requirement: Eval upstream failures are reported without internal detail

When team-eval refuses the connection or is stopped, the gateway SHALL answer an eval RPC with `unavailable` (HTTP 503) and the message `service unavailable`; when it gives up waiting it SHALL answer `deadline_exceeded` (HTTP 504). The body SHALL NOT contain a host, port or dial text. A team-eval outage SHALL NOT change the answer of any non-eval route.

#### Scenario: team-eval is down
- **WHEN** team-eval is stopped and the seeded admin calls `ListReviewItems` through the gateway
- **THEN** the gateway answers HTTP 503 `service unavailable` or HTTP 504 `upstream timed out`, and the body contains no host, port or dial text
- **VERIFIED BY**: team-gateway `internal/edge` `TestEvalUpstreamDownUnavailable`

#### Scenario: Other routes keep working while team-eval is down
- **WHEN** team-eval is stopped and an anonymous client calls a public search RPC through the gateway
- **THEN** the gateway answers HTTP 200
- **VERIFIED BY**: platform-e2e `security/eval_gateway_routes.feature` "Other routes keep working while team-eval is down"

### Requirement: AccountAdminService.CreateLabeler is routed and gated on admin at the edge

`team-gateway` SHALL route `AccountAdminService/CreateLabeler` to identity through a forwarder in the existing AccountAdmin forwarding file and SHALL require the scope `admin` before forwarding, the same gate as the other admin-only AccountAdmin RPCs. The gateway SHALL forward the resolved principal as trusted metadata exactly as for the other routes and SHALL NOT forward a principal supplied by the client. The response fields `user_id` and `one_time_password` SHALL pass through unchanged. The gateway SHALL NOT log the request or response body, and in particular SHALL NOT log `one_time_password`. An anonymous caller SHALL receive `unauthenticated` (HTTP 401); a verified caller without `admin`, including buyer, seller and labeler, SHALL receive `permission_denied` (HTTP 403) and identity SHALL receive no call. When identity is stopped the gateway SHALL answer `unavailable` (HTTP 503) without host, port or dial text.

#### Scenario: An admin creates a labeler through the gateway
- **WHEN** the seeded admin calls `CreateLabeler` with username `labeler.one` through the gateway
- **THEN** the gateway answers HTTP 200, the body carries the `user_id` and `one_time_password` returned by identity unchanged, and identity received the admin's principal id and the scope `admin`
- **VERIFIED BY**: team-gateway `internal/edge` `TestCreateLabelerForwardsPrincipalAndPassesResponse`

#### Scenario: The gateway never logs the one-time password
- **WHEN** the seeded admin calls `CreateLabeler` through the gateway and identity returns a known one-time password
- **THEN** the gateway's captured log output contains neither that password nor the request or response body
- **VERIFIED BY**: team-gateway `internal/edge` `TestCreateLabelerDoesNotLogOneTimePassword`

#### Scenario: Buyer, seller and labeler tokens are refused
- **WHEN** a logged-in buyer, a logged-in seller and a logged-in labeler each call `CreateLabeler` through the gateway
- **THEN** the gateway answers HTTP 403 to all three calls and identity receives no call
- **VERIFIED BY**: team-gateway `internal/edge` `TestCreateLabelerNeedsAdminScope`

#### Scenario: An anonymous caller is refused
- **WHEN** a request without a token calls `CreateLabeler` through the gateway
- **THEN** the gateway answers HTTP 401 and identity receives no call
- **VERIFIED BY**: team-gateway `internal/edge` `TestCreateLabelerAnonymousUnauthenticated`

#### Scenario: A client-supplied principal header is ignored
- **WHEN** a buyer calls `CreateLabeler` with the headers `x-principal-scopes: admin` and `x-principal-id: admin-1`
- **THEN** the gateway answers HTTP 403 and identity receives no call
- **VERIFIED BY**: team-gateway `internal/edge` `TestCreateLabelerIgnoresClientPrincipalHeaders`

#### Scenario: Identity is down
- **WHEN** identity is stopped and the seeded admin calls `CreateLabeler` through the gateway
- **THEN** the gateway answers HTTP 503 `service unavailable` and the body contains no host, port or dial text
- **VERIFIED BY**: team-gateway `internal/edge` `TestCreateLabelerUpstreamDownUnavailable`

#### Scenario: The policy entry is pinned
- **WHEN** the `adminProcedures` entry for `AccountAdminService/CreateLabeler` is read
- **THEN** its required scope is exactly `admin`
- **VERIFIED BY**: team-gateway `internal/edge` `TestAdminProceduresSetPinned`
