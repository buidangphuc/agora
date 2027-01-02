# admin-insights-panels Specification

## Purpose
Defines the read-only admin cockpit panels for placement, search, retention, experiment and AI-surface reports, each with explicit no-data and unavailable states instead of zeros.

## Requirements

### Requirement: Placement and search performance panel
The cockpit at `/admin/cockpit` SHALL show a placements panel built from `GetRecommendationPerformance` and `GetSearchPerformance` for a selected trailing window of 24, 72 or 168 hours (default 24), with one row per placement and `model_version` and the per-placement fallback share. The panel SHALL render values as received and SHALL show a dash, never 0, for a value it did not receive.

#### Scenario: Recommendation rows per model version
- **WHEN** an admin opens `/admin/cockpit` and the warehouse holds `home_feed` impressions served by two different `model_version` values
- **THEN** the placements panel `insights_placements` lists one row per placement and `model_version` pair with impressions, clicks, CTR, add-to-carts, purchases and conversion rate, and the `model_version` text equals the stored value verbatim
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/InsightsSection.test.tsx` `renders every panel`; `contexts/analytics/analytics/internal/rpc/reports_test.go` `TestReports_NonAdminDenied`; `apps/admin/src/features/admin/insights/insights.contract.test.tsx` `the four panels render generated responses`

#### Scenario: Search rows are shown in their own table
- **WHEN** the same window contains search impressions with a `request_id`-stamped `model_version`
- **THEN** a second table inside `insights_placements` lists the `GetSearchPerformance` rows and the recommendation table does not include them
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/PlacementsPanel.test.tsx` "renders search rows separately"

#### Scenario: Fallback share is shown per placement
- **WHEN** `GetRecommendationPerformance` returns a fallback share of 0.25 for `home_feed`
- **THEN** the panel shows "25.0%" next to `home_feed` as fallback share
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/PlacementsPanel.test.tsx` "renders fallback share as a percentage"

#### Scenario: Window selection is sent as hours
- **WHEN** the admin opens `/admin/cockpit?window=168`
- **THEN** both RPCs are called with `window_hours=168` and the panel states "7 ngày"
- **VERIFIED BY**: `apps/admin/src/lib/gateway/insights.test.ts` "sends window_hours from the selector"

#### Scenario: Window outside the allowlist falls back to the default
- **WHEN** the admin opens `/admin/cockpit?window=9999`
- **THEN** both RPCs are called with `window_hours=24` and no request carries a value above 168
- **VERIFIED BY**: `apps/admin/src/lib/gateway/insights.test.ts` "clamps unknown window to 24"

#### Scenario: No impressions in the window
- **WHEN** both RPCs return zero rows
- **THEN** the panel shows "Chưa có dữ liệu trong khoảng này" and renders no table rows and no zero metrics
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/PlacementsPanel.test.tsx` "empty result shows the empty state"

#### Scenario: Report service unavailable
- **WHEN** `analytics` returns `UNAVAILABLE` or the call times out after 5 s
- **THEN** the panel shows "Tạm thời không có số liệu", renders no numbers, and the rest of the cockpit still renders
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/PlacementsPanel.test.tsx` "unavailable shows a message without numbers"

#### Scenario: Placement report denied without admin scope
- **WHEN** the gateway answers `GetRecommendationPerformance` with `PERMISSION_DENIED` because the session lacks the permission `insight.view`
- **THEN** the page shows the 403 result and renders no placement numbers
- **VERIFIED BY**: `apps/admin/src/lib/gateway/insights.test.ts` "maps PermissionDenied to forbidden"

### Requirement: Retention cohort panel
The cockpit SHALL show a retention panel from `GetRetentionCohorts` with one row per weekly cohort (cohort week, size, D1, D7, D30, 30-day repeat-purchase rate and the weekly-active series), for a selected span of 4, 12 or 26 weeks (default 12). The `weeks` value sent SHALL always be within 1..26. Each row SHALL also show "Tài khoản mới", the accounts created in that week from `GetAccountStats`, and the cohort size as a share of it; without accounts in the week, or when `GetAccountStats` fails, both SHALL show "—" and the cohorts SHALL stay.

#### Scenario: Cohort rows
- **WHEN** an admin opens `/admin/cockpit` and `GetRetentionCohorts` returns a cohort for week 2026-11-02 with size 40, d1 0.5, d7 0.25, d30 0.1 and repeat_purchase_30d 0.05
- **THEN** `insights_retention` shows a row "2026-11-02", size 40, "50.0%", "25.0%", "10.0%" and "5.0%"
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/PlacementsPanel.test.tsx` `renders one row per placement and model version verbatim`; `contexts/analytics/analytics/internal/rpc/performance_test.go` `TestGetRecommendationPerformance`; `apps/admin/src/features/admin/insights/insights.contract.test.tsx` `the four panels render generated responses`

#### Scenario: Weekly-active series is shown in order
- **WHEN** a cohort carries `weekly_active` of [1, 0.6, 0.4]
- **THEN** the row lists "100.0%", "60.0%", "40.0%" for weeks 0, 1 and 2 in that order
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/RetentionPanel.test.tsx` "renders weekly active in order"

#### Scenario: Span selection is sent as weeks
- **WHEN** the admin opens `/admin/cockpit?weeks=26`
- **THEN** `GetRetentionCohorts` is called with `weeks=26`
- **VERIFIED BY**: `apps/admin/src/lib/gateway/insights.test.ts` "sends weeks from the selector"

#### Scenario: Weeks above the upper bound is not sent
- **WHEN** the admin opens `/admin/cockpit?weeks=27`
- **THEN** `GetRetentionCohorts` is called with `weeks=12`
- **VERIFIED BY**: `apps/admin/src/lib/gateway/insights.test.ts` "clamps unknown weeks to 12"

#### Scenario: No cohorts yet
- **WHEN** `GetRetentionCohorts` returns an empty list
- **THEN** the panel shows "Chưa có nhóm đăng ký nào" and no zero percentages
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/RetentionPanel.test.tsx` "empty list shows the empty state"

#### Scenario: Retention report unavailable
- **WHEN** `GetRetentionCohorts` returns `UNAVAILABLE`
- **THEN** the panel shows "Tạm thời không có số liệu" with no numbers while the other three panels still render
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/InsightsSection.test.tsx` "one failing panel does not blank the others"

#### Scenario: Account numbers: The cohort stands next to the real sign-ups
- **WHEN** a cohort of 40 stands in a week with 50 new accounts, another in a week with 0, and `GetAccountStats` fails in a second case
- **THEN** the first row shows 50 and "80.0%", the second 0 and "—", and in the second case both columns show "—" while the cohorts stay
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/RetentionPanel.test.tsx` `shows new accounts and the share that analytics sees`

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

### Requirement: AI surface panel
The cockpit SHALL show an AI-surfaces panel from `GetAiSurfaceReport` for a range of 7, 14 or 30 days (default 7), with one row per surface and `model_version` giving shown, accepted, edited, dismissed and the accepted and dismissed share of shown. The share SHALL be a dash when `shown` is 0.

#### Scenario: Surface rows with shares
- **WHEN** the report returns surface `assistant` and `model_version` `mock:v1|hybrid-v2` with shown 10, accepted 4, edited 1, dismissed 2
- **THEN** `insights_ai_surfaces` shows that row with 10, 4, 1, 2, accepted "40.0%" and dismissed "20.0%"
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/AiSurfacesPanel.test.tsx` `renders surface rows with accepted and dismissed shares`

#### Scenario: Zero shown has no share
- **WHEN** a row has shown 0 and dismissed 3
- **THEN** the accepted and dismissed share cells show a dash
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/AiSurfacesPanel.test.tsx` "zero shown renders a dash share"

#### Scenario: Range is sent as a time window
- **WHEN** the admin opens `/admin/cockpit?range=30` at server time T
- **THEN** `GetAiSurfaceReport` and `GetExperimentReadout` are called with `to=T` and `from=T-30d`
- **VERIFIED BY**: `apps/admin/src/lib/gateway/insights.test.ts` "range becomes from and to"

#### Scenario: Range outside the allowlist falls back
- **WHEN** the admin opens `/admin/cockpit?range=365`
- **THEN** the range used is 7 days
- **VERIFIED BY**: `apps/admin/src/lib/gateway/insights.test.ts` "clamps unknown range to 7"

#### Scenario: No AI interactions in range
- **WHEN** the report returns no rows
- **THEN** the panel shows "Chưa có tương tác AI trong khoảng này" and no table rows
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/AiSurfacesPanel.test.tsx` "empty result shows the empty state"

#### Scenario: AI report unavailable
- **WHEN** `GetAiSurfaceReport` fails or times out after 5 s
- **THEN** the panel shows "Tạm thời không có số liệu" with no numbers
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/AiSurfacesPanel.test.tsx` "unavailable shows a message without numbers"

### Requirement: Admin-only server-side access to the insight reports
The six report calls SHALL run only in server code with the per-request session bearer, only for a principal whose scopes include `insight.view`, and SHALL NOT send the bearer, an upstream error message or a personal identifier to the browser. The panels SHALL display aggregates only.

#### Scenario: Admin sees all four panels
- **WHEN** a logged-in admin opens `/admin/cockpit`
- **THEN** `insights_placements`, `insights_retention`, `insights_experiments` and `insights_ai_surfaces` are present on the page
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/RetentionPanel.test.tsx` `renders cohort week, size and rates`; `contexts/analytics/analytics/internal/query/reports_test.go` `TestRetention_AnchorIsFirstSignUpWeek`; `apps/admin/src/features/admin/insights/insights.contract.test.tsx` `the four panels render generated responses`

#### Scenario: Non-admin gets no report calls
- **WHEN** a logged-in user without the permission `insight.view` opens `/admin/cockpit`
- **THEN** the existing 403 result is shown, none of the four panels is rendered and no report RPC is called
- **VERIFIED BY**: `apps/admin/src/app/admin/cockpit/page.test.tsx` "non-admin renders 403 and calls no report RPC"

#### Scenario: Gateway denies a report call
- **WHEN** the gateway answers a report RPC with `PERMISSION_DENIED` for a session that decoded as admin
- **THEN** the page shows the 403 result and no report numbers
- **VERIFIED BY**: `apps/admin/src/app/admin/cockpit/page.test.tsx` "gateway permission denied renders 403"

#### Scenario: Anonymous visitor is redirected from the cockpit
- **WHEN** a visitor with no session opens `/admin/cockpit`
- **THEN** the response redirects to the login page and no report RPC is called
- **VERIFIED BY**: `apps/admin/src/app/admin/cockpit/page.test.tsx` "guest is redirected to login"

#### Scenario: Expired session is redirected
- **WHEN** a report RPC answers `UNAUTHENTICATED`
- **THEN** the page redirects to the login page instead of rendering an empty panel
- **VERIFIED BY**: `apps/admin/src/lib/gateway/insights.test.ts` "maps Unauthenticated to unauthenticated"

#### Scenario: Bearer and upstream text never reach the browser
- **WHEN** the cockpit page HTML is rendered while a report RPC fails with a message containing an internal address
- **THEN** the HTML contains neither the bearer token nor that message
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/InsightsSection.test.tsx` "serialized output has no token or upstream text"

### Requirement: Account panel
The cockpit SHALL show a panel with the number of new accounts in the chosen span and the three personalisation counts of `GetAccountStats`: accepted, refused and without an answer. It SHALL show the rate accepted / (accepted + refused) from 20 answers on and no rate below. It SHALL say that visitors without an account are not counted and that an answer given before the sign-in is not on the account.

#### Scenario: Account numbers: The rate needs 20 answers
- **WHEN** 15 users accepted and 4 refused, and then 15 accepted and 5 refused
- **THEN** the panel shows the counts without a rate first, and then "75.0%"
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/AccountsPanel.test.tsx` `shows the rate from 20 answers on`

#### Scenario: Account numbers: The panel without numbers
- **WHEN** `GetAccountStats` fails
- **THEN** the panel shows "Tạm thời không có số liệu" and no number, and the other panels stay
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/AccountsPanel.test.tsx` `an outage shows a message without numbers`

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
