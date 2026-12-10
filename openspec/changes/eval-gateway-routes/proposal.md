## Why

initiative: llm-eval-platform

The labelling screen (team-frontend-admin) and the buyer thumbs (team-frontend) reach services only through
team-gateway. team-eval (slice eval-labeling-service) serves `LabelingService`, `EvalAdminService` and
`FeedbackService`, but the gateway has no route, no scope gate and no upstream client for it. Without the edge
policy a browser cannot call it, and a mistake in the gate would let a buyer read blind labelling tasks or let any
client write L1 run history.

## What Changes

- **team-gateway**:
  - New upstream address `UPSTREAM_EVAL_ADDR` (required, no disabled mode) and a gRPC client for team-eval's three services.
  - Three forwarders (`LabelingForwarder`, `EvalAdminForwarder`, `FeedbackForwarder`) mounted on the Connect edge. They forward the principal as trusted metadata through `Edge.outgoing`, exactly like the other forwarders. Reads use `callRead`; `SubmitLabel`, `CreateBatch`, `ResolveReviewItem`, `RecordAssistantFeedback` and `NextTask` use `callWrite` (no retry).
  - `adminProcedures` maps `LabelingService/NextTask` and `LabelingService/SubmitLabel` to `eval.label`, the six `EvalAdminService` procedures other than `RecordEvalRun` to `eval.admin`, and `FeedbackService/RecordAssistantFeedback` to `ai:use`.
  - `EvalAdminService/RecordEvalRun` is NOT routed: the forwarder embeds the unimplemented handler, so every caller gets `unimplemented` (HTTP 501). team-ai calls it directly over internal gRPC as `service-team-ai` with scope `eval.run` (granted to no role), bypassing the gateway.
  - The gateway overwrites any client-supplied principal metadata (id, type, scopes) with the verified-token principal, so no external caller can act as `service-eval-synth` or `service-team-ai`.
- **CreateLabeler (human decision 2026-12-10)**: a forwarder for `AccountAdminService.CreateLabeler` in `internal/edge/accountadmin.go` (existing AccountAdmin forwarding file) plus an `adminProcedures` entry gated on scope `admin` (same gate as the other admin-only AccountAdmin RPCs). It uses the existing identity upstream client (no new address), `callWrite` (no retry), forwards the principal as for the other routes, passes `user_id` and `one_time_password` through unchanged and never logs them.
- **platform-core / compose** (`docker-compose.services.yaml`): the gateway service gets `UPSTREAM_EVAL_ADDR` (team-eval gRPC port 50067); this file is edited by eval-labeling-service too, so the two slices are serialised.
- **platform-e2e**: `security/eval_gateway_routes.feature`.

Repos touched: team-gateway, platform-e2e (feature), compose env. **No proto change** (consumes `platform/eval/v1` from eval-contract).

Uses: `AccountAdminService.CreateLabeler` (identity, slice eval-labeler-role), plus the eval services above.

Depends on: eval-contract (generated `evalv1`/`evalv1connect`), eval-labeling-service (the upstream).

## Capabilities

### New Capabilities
- None.

### Modified Capabilities
- `edge-route-policy`: `CreateLabeler` gated on `admin`; eval procedures gated on `eval.label`, `eval.admin`, `ai:use`; `RecordEvalRun` not routed; eval upstream failures reported without detail.
- `gateway-service-runtime`: one more required upstream address, `UPSTREAM_EVAL_ADDR`.

## NFR

- Latency: the edge adds at most 20 ms p95 over the upstream call for the eval RPCs (scope check + metadata forward only). The `NextTask` budget of 200 ms p95 (initiative) is end to end and unchanged.
- Availability: the gateway stays healthy and keeps serving every other route while team-eval is down; only eval routes answer `unavailable`.
- Limits: the default rate limit (`RATE_LIMIT_RPS`, `RATE_LIMIT_BURST`) and call timeout (`CALL_TIMEOUT_SECONDS`) apply; no new key except the upstream address.
- Writes are never retried by the gateway.

## Data classification

| field | class | purpose | consent basis | retention |
|---|---|---|---|---|
| Principal id/type/scopes (metadata) | personal (internal id) | authorise the call in team-eval and attribute the label | contract (staff/contractor account) | not stored by the gateway |
| Blind task content, critiques, edited answers (in transit) | may hold redacted real-trace text (admin only) | labelling | legitimate interest of the platform, real traces to `admin` only | not stored or logged by the gateway; team-eval owns retention |
| `one_time_password` (response of CreateLabeler, in transit) | secret credential | first login of a new labeler | contract (staff/contractor account) | never stored or logged by the gateway; identity owns it |
| Labeler `username` (request of CreateLabeler, in transit) | personal | create the account | contract | not stored or logged by the gateway |
| Buyer thumbs `request_id`, `helpful` (in transit) | personal when linked to a buyer | feedback signal | analytics consent, checked server-side by team-eval, not by the gateway | not stored or logged by the gateway |

The gateway SHALL NOT log request or response bodies of these RPCs and SHALL NOT log a raw user id (existing principal-log fingerprint rule applies).

## Threat model

- Assets: blind labelling tasks (including real-trace text), judge and labeller reliability data, L1 run history, buyer feedback integrity.
- Abuse cases (CreateLabeler): (a) a non-admin mints a labeler account and obtains a password; (b) the one-time password leaks via gateway logs; (c) a forged `x-principal-*` header claims `admin`; (d) identity outage leaks host or port.
- Abuse cases: (1) an anonymous or buyer caller reads tasks or batch reports; (2) a labeler calls `EvalAdminService` (creating batches, reading labeller stats); (3) any browser client writes `RecordEvalRun` to forge L1 history; (4) a client forges the principal with its own `x-principal-*` headers to claim `eval.admin`, `service-eval-synth` or `service-team-ai`; (5) a caller without `ai:use` floods thumbs; (6) team-eval outage leaks host or port in the error.
- Authz rule: `eval.label` for `LabelingService`; `eval.admin` for `EvalAdminService`; `ai:use` for `FeedbackService`; `RecordEvalRun` has no public route; `admin` for `AccountAdminService/CreateLabeler`. The gate is defence in depth: team-eval stays the authoritative check (blinding, synthetic-only for labelers, consent). The principal is built at the edge from the verified token only, never from inbound headers.
