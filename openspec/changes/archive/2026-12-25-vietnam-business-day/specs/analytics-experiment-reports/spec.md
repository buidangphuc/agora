## ADDED Requirements

### Requirement: Retention cohorts report by Vietnam week
WHEN an admin calls `AnalyticsQueryService.GetRetentionCohorts`, THE SYSTEM SHALL return one `RetentionCohort` per non-empty weekly cohort, anchored on the Monday in Vietnam (`vietnam-business-day`) of each user's first `sign_up` event, with `cohort_size`, `d1`, `d7`, `d30`, `weekly_active` and `repeat_purchase_30d` computed from `tracking_events_resolved` and `order_facts_net`, so a fully cancelled or refunded order is not a purchase. Day N, the activity weeks and the check that a day or a week has ended SHALL use Vietnam days. The 30 days of the repeat purchase SHALL be counted from moment to moment. `weeks` SHALL default to 12 and be at most 26.

#### Scenario: Cohort is anchored on the first sign_up week
- **WHEN** an admin calls `GetRetentionCohorts` and 3 users have a first `sign_up` on Wednesday of week W, one of them with a second `sign_up` two weeks later
- **THEN** exactly one cohort has `cohort_week` equal to the Monday of W with `cohort_size` 3
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/reports_test.go` "TestRetention_AnchorIsFirstSignUpWeek"

#### Scenario: Day-N retention counts the exact Vietnam day
- **WHEN** a cohort of 4 users has 2 users with an event on day 1 after signup, 1 with an event on day 7 and none on day 30, all three days fully elapsed
- **THEN** the cohort reports `d1` 0.5, `d7` 0.25 and `d30` 0
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/reports_test.go` "TestRetention_DayNIsExactDay"

#### Scenario: Weekly activity lists elapsed weeks only
- **WHEN** a cohort is 3 weeks old at the request time and 2 of its 4 users have events in week 1 after signup
- **THEN** `weekly_active` has 3 entries (weeks 0, 1 and 2) and entry 1 equals 0.5
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/reports_test.go` "TestRetention_WeeklyActiveOnlyElapsedWeeks"

#### Scenario: Repeat purchase uses the 30-day window
- **WHEN** a cohort has 2 buyers whose first paid orders are over 30 days old, one with a second paid order 10 days after the first and one with a second 40 days after the first
- **THEN** `repeat_purchase_30d` equals 0.5
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/reports_test.go` "TestRetention_RepeatPurchaseWithin30Days"

#### Scenario: A cohort too young to measure a metric reports zero
- **WHEN** a cohort signed up 3 days ago and the request asks for it
- **THEN** its `d7`, `d30` and `repeat_purchase_30d` are 0 and its `d1` is computed from the members whose day 1 has elapsed
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/reports_test.go` "TestRetention_YoungCohortReportsZero"

#### Scenario: Users without a sign_up event are excluded
- **WHEN** a user has events and a paid order but no `sign_up` event
- **THEN** that user is counted in no cohort and no cohort size changes
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/reports_test.go` "TestRetention_NoSignUpExcluded"

#### Scenario: An empty warehouse returns an empty list
- **WHEN** an admin calls `GetRetentionCohorts` on a warehouse with no `sign_up` events
- **THEN** the response has 0 cohorts and the call succeeds
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/reports_test.go` `TestRetention_EmptyWarehouseReturnsEmptyList`

#### Scenario: Default and maximum weeks
- **WHEN** an admin calls `GetRetentionCohorts` with `weeks` 0, then with `weeks` 26
- **THEN** the first call considers 12 consecutive cohort weeks and the second 26, each starting at the Monday in Vietnam
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/reports_test.go` "TestRetention_WeeksDefaultAndBoundary", `contexts/analytics/analytics/internal/query/reports_test.go` "TestRetention_WindowStartsAtTheVietnamMonday"

#### Scenario: Weeks above 26 is rejected
- **WHEN** an admin calls `GetRetentionCohorts` with `weeks` 27
- **THEN** the call fails with `InvalidArgument` naming `weeks` and the repository is not queried
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/reports_test.go` "TestRetention_WeeksAboveMaxRejected"

#### Scenario: Non-admin cannot read retention
- **WHEN** a caller with a seller principal and without scope `admin` calls `GetRetentionCohorts`
- **THEN** the call fails with `PermissionDenied` and no query runs
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/reports_test.go` "TestReports_NonAdminDenied"

#### Scenario: Warehouse without the capability is unavailable
- **WHEN** an admin calls `GetRetentionCohorts` and the repository does not implement the retention capability or its query fails
- **THEN** the call fails with `Unavailable` and returns no cohorts
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/reports_test.go` "TestReports_UnsupportedIsUnavailable"

#### Scenario: A cancelled second order is not a repeat purchase
- **WHEN** a cohort has 1 buyer with a paid order over 30 days old and a second paid order 10 days later that was cancelled
- **THEN** `repeat_purchase_30d` equals 0
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/net_orders_test.go` `TestCancelledSecondOrderIsNoRepeatPurchase`

#### Scenario: A sign-up on Sunday evening UTC belongs to the Monday in Vietnam
- **WHEN** a user signs up on Sunday 2026-08-09 at 18:00 UTC and is active on 2026-08-10 at 17:30 UTC
- **THEN** the user is in the cohort 2026-08-10, `d1` is 1 and week 0 counts the user
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/reports_test.go` `TestRetention_SundayEveningSignUpBelongsToMonday`

#### Scenario: A day and a week end at midnight in Vietnam
- **WHEN** the report is read one minute before and exactly at Monday 00:00 in Vietnam, 17:00 UTC on Sunday
- **THEN** the week and the day that end there are not counted before that moment and are counted from it
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/reports_test.go` `TestRetention_DayAndWeekEndAtMidnightInVietnam`

## REMOVED Requirements

### Requirement: Retention cohorts report

**Reason**: Days and weeks are cut in Vietnam time and no longer in UTC, and the scenario of day N named the UTC day.

**Migration**: `Retention cohorts report by Vietnam week` replaces it with the same RPC, fields and access rule.
