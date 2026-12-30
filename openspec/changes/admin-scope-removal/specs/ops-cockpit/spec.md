## MODIFIED Requirements

### Requirement: Only admins can read the cockpit

`GET /api/admin/metrics` SHALL require an authenticated principal with the `insight.view`
scope: no token SHALL return 401 and a non-admin token SHALL return 403, before any
upstream call. The `/admin/cockpit` page SHALL check the session server-side, send a
non-admin or anonymous visitor to `/login` (anonymous) or a 403 result (non-admin), and
fetch the cockpit data server-side with the session token (the browser never needs the
token).

#### Scenario: Anonymous request is rejected

- **WHEN** `GET /api/admin/metrics` is called without a token
- **THEN** the gateway returns 401 and does not query Prometheus, `analytics` or
  Jaeger
- **VERIFIED BY**: `edge/gateway/internal/edge/cockpit_test.go` `TestCockpitAdminGate`

#### Scenario: A buyer cannot open the cockpit

- **WHEN** a signed-in buyer (no permission `insight.view`) opens `/admin/cockpit` or calls
  `/api/admin/metrics`
- **THEN** the page renders a 403 result and the endpoint returns 403
- **VERIFIED BY**: `edge/gateway/internal/edge/cockpit_test.go` `TestCockpitAdminGate`, `apps/admin/src/app/admin/cockpit/page.test.tsx` `renders a 403 result for a signed-in non-admin`

#### Scenario: An admin sees the cockpit

- **WHEN** a signed-in admin opens `/admin/cockpit`
- **THEN** the page renders the metrics returned by the gateway for that admin
- **VERIFIED BY**: `apps/admin/src/app/admin/cockpit/page.test.tsx` `fetches server-side with the session token and renders the metrics`; `apps/admin/src/features/admin/Cockpit.test.tsx` `renders the order count, GMV, recent orders and traces from the payload`; `apps/admin/src/features/admin/TrackingQualityPanel.test.tsx` `renders status, reasons, last ingest time and per-type rows`; `edge/gateway/internal/edge/cockpit_test.go` `TestCockpitTrackingQuality`; `edge/gateway/internal/edge/cockpit_contract_test.go` `TestCockpitAnswerIsTheOneTheAdminAppReads`; `apps/admin/src/lib/gateway/cockpit.contract.test.tsx` `shows every figure of a complete answer`
