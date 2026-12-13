## 1. Code track (team-gateway, test-first)

- [x] 1.1 Config: add `UPSTREAM_EVAL_ADDR` (required, no default, in `.env.example` and the upstream-address validation list); verify `internal/config` tests red then green (gateway-service-runtime: empty eval address rejected, env example lists it)
- [x] 1.2 Upstream: add `Eval` clients (`LabelingServiceClient`, `EvalAdminServiceClient`, `FeedbackServiceClient`) over one conn in `internal/upstream/clients.go` and the `Dial` routing table; verify the dial test names the eval upstream
- [x] 1.3 Forwarders: `LabelingForwarder`, `EvalAdminForwarder`, `FeedbackForwarder` over `Edge.outgoing`; `callRead` for `GetBatchReport`, `ListLabelerStats`, `GetJudgeAgreement`, `ListReviewItems`, `callWrite` for the rest; `RecordEvalRun` left to the embedded unimplemented handler; mount in `internal/app/run.go`; verify `internal/edge` tests (edge-route-policy: labeler gets a task, seeded admin creates a batch, buyer records thumbs, label submission not retried, RecordEvalRun not routed, upstream down)
- [x] 1.4 Policy: add the nine eval procedures to `adminProcedures` (`eval.label`, `eval.admin`, `ai:use`); update the pinned-set test; verify anonymous 401, wrong scope 403, forged `x-principal-*` ignored and overwritten (TestEvalProceduresOverwriteClientPrincipal, TestRecordEvalRunForgedServicePrincipalNotRouted), labeler on admin RPC 403, labeler on feedback 403 (edge-route-policy: all gate and pin scenarios)
- [x] 1.5 Logging: confirm no body or raw id is logged for eval RPCs; verify the principal-log test still passes
- [x] 1.5b CreateLabeler: forwarder in `internal/edge/accountadmin.go` over the existing identity client with `callWrite`, plus `adminProcedures` entry `AccountAdminService/CreateLabeler` -> `admin`; extend the pinned-set test; verify admin 200 with response passthrough, no password in logs, buyer/seller/labeler 403, anonymous 401, forged headers ignored, identity down 503 (edge-route-policy: all CreateLabeler scenarios)
- [x] 1.6 Compose: set `UPSTREAM_EVAL_ADDR` (team-eval:50067) on the gateway in `docker-compose.services.yaml` (hot file shared with eval-labeling-service; build serialised after it); verify `docker compose config`
- [x] 1.7 `make lint`, `go vet ./... && go test ./...`; `auth-scope-reviewer` over the diff: all nine routed eval procedures and `CreateLabeler` gated, `RecordEvalRun` unrouted

## 2. E2E track (platform-e2e; team-gateway FEATURES.yaml)

- [x] 2.1 [e2e] FEATURES.yaml acceptance entries in team-gateway (capability: edge-route-policy, gateway-service-runtime) status `planned`, note `needs rebuild`; verify `make -C platform-e2e features-check`
- [x] 2.2 [e2e] `security/eval_gateway_routes.feature` covering every scenario of the edge-route-policy and gateway-service-runtime deltas, with a labeler token, the seeded admin, a buyer and an anonymous caller, and a team-eval stop/start step; verify ruff, black, pytest collection (capability: `edge-route-policy`; also gateway-service-runtime)
- [x] 2.2b [e2e] Add CreateLabeler scenarios to `security/eval_gateway_routes.feature`: seeded admin 200 with `user_id` and `one_time_password`, buyer/seller/labeler 403, anonymous 401, identity stop/start 503; verify ruff, black, pytest collection (capability: `edge-route-policy`, scenario: `Buyer, seller and labeler tokens are refused`)
- [x] 2.3 [e2e] After rebuilding team-gateway (and team-eval built by eval-labeling-service): run the feature in a feature env via `agora_env.py` green and flip FEATURES entries to `automated` (capability: `edge-route-policy`)

## 3. Verify

- [x] 3.1 Gate: `openspec validate eval-gateway-routes --strict`, `scripts/asdlc/spec_lint.py eval-gateway-routes`, `make -C platform-e2e features-check`
