## ADDED Requirements

### Requirement: The overview speaks to staff and keeps engineer tools apart

`/admin/cockpit` SHALL be in Vietnamese. It SHALL show orders, revenue, recent orders and the reports first, and gateway load, service health, tracking quality, traces and tool links under the heading "Công cụ cho kỹ sư". The recent orders SHALL claim no time window and SHALL show the date and time of each order. The revenue figure SHALL be named as the value of goods sold by all sellers. Each trace SHALL link under `JAEGER_UI_URL`. A link to Jaeger, Kafka UI or Grafana, and the list of traces for Jaeger, SHALL be drawn only when `JAEGER_UI_URL`, `KAFKA_UI_URL` or `GRAFANA_URL` holds an `http` or `https` address.

#### Scenario: Admin frames: Engineer tools stand apart
- **WHEN** staff open the overview with all addresses configured
- **THEN** the overview is Vietnamese, and health, traces and tool links are under the engineer heading
- **VERIFIED BY**: `apps/admin/src/features/admin/Cockpit.test.tsx` `puts the engineer tools under their own heading`; `apps/admin/src/features/admin/Cockpit.test.tsx` `speaks Vietnamese to staff`

#### Scenario: Admin frames: A tool without an address is not offered
- **WHEN** only `GRAFANA_URL` is configured
- **THEN** only Grafana is linked and no trace list is drawn
- **VERIFIED BY**: `apps/admin/src/features/admin/Cockpit.test.tsx` `offers no tool whose address is not configured`; `apps/admin/src/lib/engineerTools.test.ts` `offers no tool without an address`

#### Scenario: Admin frames: Figures are named for what they are
- **WHEN** staff open the overview
- **THEN** the recent orders carry their date and no time window, and the revenue is named as the goods value of all sellers
- **VERIFIED BY**: `apps/admin/src/features/admin/Cockpit.test.tsx` `claims no time window for the recent orders and dates each one`; `apps/admin/src/features/admin/Cockpit.test.tsx` `names the figure as the goods value of all sellers`

#### Scenario: Admin frames: A trace links to the configured Jaeger
- **WHEN** `JAEGER_UI_URL` is set
- **THEN** each trace links under that address
- **VERIFIED BY**: `apps/admin/src/features/admin/Cockpit.test.tsx` `links each trace under the configured Jaeger address`

### Requirement: A report form keeps the choices of the other reports

Sending the form of one report on the overview SHALL keep the window, the weeks, the range and the flag of the others.

#### Scenario: Admin frames: A report form keeps the other choices
- **WHEN** staff send the form of one report
- **THEN** the choices of the other reports are not reset
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/InsightsSection.test.tsx` `keeps the other choices when one report form is sent`

## MODIFIED Requirements

### Requirement: Experiment readout panel
The cockpit SHALL show an experiments panel from `GetExperimentReadout` for the flag key the admin enters and a range of 7, 14 or 30 days (default 7), with one row per variant (exposed, converted, rate, 95% interval) and the conversion window in days. The panel SHALL render the interval as received and SHALL NOT compute rates or intervals itself. The flag key SHALL match `^[a-z0-9][a-z0-9_.-]{0,63}$` before any call is made.

#### Scenario: Variant rows with interval
- **WHEN** the admin opens `/admin/cockpit?flag=home_feed_ranker` and the readout returns variant `control` exposed 200 converted 20 rate 0.1 ci_low 0.066 ci_high 0.149
- **THEN** `insights_experiments` shows a `control` row with 200, 20, "10.0%" and "6.6% – 14.9%"
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/ExperimentsPanel.test.tsx` `renders variant rows with rate and interval`, `contexts/analytics/analytics/internal/rpc/reports_test.go` `TestWilson_KnownValues`, `edge/gateway/internal/edge/collector_test.go` `TestHandleTrackLoopEventPrincipalFromCookie`

#### Scenario: Conversion window is stated
- **WHEN** the response has `window_days=7`
- **THEN** the panel states "Cửa sổ chuyển đổi: 7 ngày"
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/ExperimentsPanel.test.tsx` "shows the conversion window"

#### Scenario: Interval is not recomputed
- **WHEN** the response rate is 0.1 and ci_low and ci_high are 0.05 and 0.2
- **THEN** the panel shows "5.0% – 20.0%", the values received, not a value derived from exposed and converted
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/ExperimentsPanel.test.tsx` "renders the received interval"

#### Scenario: No flag entered
- **WHEN** the admin opens `/admin/cockpit` without a `flag` parameter
- **THEN** the panel shows "Nhập mã thử nghiệm để xem kết quả" and `GetExperimentReadout` is not called
- **VERIFIED BY**: `apps/admin/src/lib/gateway/insights.test.ts` "makes no call without a flag"

#### Scenario: Malformed flag key is rejected
- **WHEN** the admin opens `/admin/cockpit?flag=` followed by 65 characters or a value containing a space or markup
- **THEN** the panel shows "Mã thử nghiệm không hợp lệ", `GetExperimentReadout` is not called and the value is rendered as escaped text
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/ExperimentsPanel.test.tsx` "rejects a malformed flag key"

#### Scenario: Flag key at the length boundary
- **WHEN** the flag key is exactly 64 characters matching the pattern
- **THEN** `GetExperimentReadout` is called with that key
- **VERIFIED BY**: `apps/admin/src/lib/gateway/insights.test.ts` "accepts a 64 character flag"

#### Scenario: Flag with no exposures
- **WHEN** the readout returns no variants for a valid flag
- **THEN** the panel shows "Chưa có lượt hiển thị cho mã này" and no zero rows
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/ExperimentsPanel.test.tsx` "no variants shows the empty state"

#### Scenario: Upstream rejects the request
- **WHEN** `GetExperimentReadout` returns `INVALID_ARGUMENT`
- **THEN** the panel shows "Tham số không hợp lệ" with no upstream message text and the other panels still render
- **VERIFIED BY**: `apps/admin/src/lib/gateway/insights.test.ts` "maps InvalidArgument to invalid without a message"

#### Scenario: Experiment readout denied without admin scope
- **WHEN** the gateway answers `GetExperimentReadout` with `PERMISSION_DENIED` because the session lacks the permission `insight.view`
- **THEN** the page shows the 403 result and renders no variant rows
- **VERIFIED BY**: `apps/admin/src/lib/gateway/insights.test.ts` "maps PermissionDenied to forbidden"
