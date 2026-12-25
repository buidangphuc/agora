## ADDED Requirements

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

## MODIFIED Requirements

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

### Requirement: Admin-only server-side access to the insight reports
The six report calls SHALL run only in server code with the per-request session bearer, only for a principal whose scopes include `admin`, and SHALL NOT send the bearer, an upstream error message or a personal identifier to the browser. The panels SHALL display aggregates only.

#### Scenario: Admin sees all four panels
- **WHEN** a logged-in admin opens `/admin/cockpit`
- **THEN** `insights_placements`, `insights_retention`, `insights_experiments` and `insights_ai_surfaces` are present on the page
- **VERIFIED BY**: `apps/admin/src/features/admin/insights/RetentionPanel.test.tsx` `renders cohort week, size and rates`; `contexts/analytics/analytics/internal/query/reports_test.go` `TestRetention_AnchorIsFirstSignUpWeek`; `apps/admin/src/features/admin/insights/insights.contract.test.tsx` `the four panels render generated responses`

#### Scenario: Non-admin gets no report calls
- **WHEN** a logged-in user without the `admin` scope opens `/admin/cockpit`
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
