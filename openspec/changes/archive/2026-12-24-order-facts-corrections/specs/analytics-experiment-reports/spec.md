## MODIFIED Requirements

### Requirement: Retention cohorts report
WHEN an admin calls `AnalyticsQueryService.GetRetentionCohorts`, THE SYSTEM SHALL return one `RetentionCohort` per non-empty weekly cohort, anchored on the UTC Monday of each user's first `sign_up` event, with `cohort_size`, `d1`, `d7`, `d30`, `weekly_active` and `repeat_purchase_30d` computed from `tracking_events_resolved` and `order_facts_net`, so a fully cancelled or refunded order is not a purchase. `weeks` SHALL default to 12 and be at most 26.

#### Scenario: Cohort is anchored on the first sign_up week
- **WHEN** an admin calls `GetRetentionCohorts` and 3 users have a first `sign_up` on Wednesday of week W, one of them with a second `sign_up` two weeks later
- **THEN** exactly one cohort has `cohort_week` equal to the Monday of W with `cohort_size` 3
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/reports_test.go` "TestRetention_AnchorIsFirstSignUpWeek"

#### Scenario: Day-N retention counts the exact UTC day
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
- **THEN** the first call considers 12 consecutive cohort weeks and the second 26, each starting at the UTC Monday
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/reports_test.go` "TestRetention_WeeksDefaultAndBoundary"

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

### Requirement: Experiment readout
WHEN an admin calls `AnalyticsQueryService.GetExperimentReadout` with a `flag`, THE SYSTEM SHALL return one `ExperimentVariantRow` per variant exposed in `[from, to]`, counting each visitor once in the variant of their first exposure, `converted` as visitors with a paid order within 7 days after that exposure that is still in `order_facts_net`, `rate = converted / exposed` and a 95% Wilson interval computed in `analytics`, and `window_days` 7. The variant `unassigned` SHALL be excluded.

#### Scenario: A visitor is counted once in the first variant
- **WHEN** one visitor has exposures to flag F as variant `a` and later as variant `b`
- **THEN** variant `a` has `exposed` 1 and variant `b` has no row
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/reports_test.go` "TestExperiment_FirstExposureWins"

#### Scenario: Conversion within seven days of first exposure
- **WHEN** a logged-in visitor is exposed at T and has a PAID order line at T + 6 days, and another is exposed at T and pays at T + 8 days
- **THEN** the variant has `exposed` 2 and `converted` 1 and `rate` 0.5
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/reports_test.go` "TestExperiment_ConversionWindowSevenDays"

#### Scenario: A paid order before the exposure does not convert
- **WHEN** a visitor has a PAID order line at T - 1 day and is first exposed at T
- **THEN** the visitor is exposed and not converted
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/reports_test.go` "TestExperiment_OrderBeforeExposureDoesNotConvert"

#### Scenario: Wilson interval for a known sample
- **WHEN** a variant has `exposed` 100 and `converted` 20
- **THEN** `ci_low` is 0.1334 and `ci_high` is 0.2888 to four decimals
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/reports_test.go` "TestWilson_KnownValues"

#### Scenario: Wilson interval boundaries
- **WHEN** a variant has `exposed` 0, or `converted` equals `exposed` at 10
- **THEN** the first has `rate`, `ci_low` and `ci_high` all 0, and the second has `ci_high` 1 and `ci_low` below 1
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/reports_test.go` "TestWilson_ZeroAndFullBoundaries"

#### Scenario: Unassigned and other flags are excluded
- **WHEN** exposures exist for variant `unassigned` of flag F and for a different flag G
- **THEN** the readout for F has no `unassigned` row and no row from G
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/reports_test.go` "TestExperiment_UnassignedAndOtherFlagsExcluded"

#### Scenario: Anonymous visitors count as exposed only
- **WHEN** an anonymous visitor with no stitched user is exposed to variant `a`
- **THEN** variant `a` counts the visitor in `exposed` and not in `converted`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/reports_test.go` "TestExperiment_AnonymousNeverConverts"

#### Scenario: Unknown flag returns no variants
- **WHEN** an admin calls `GetExperimentReadout` for a flag with no exposure in the window
- **THEN** the response has 0 variants and `window_days` 7
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/reports_test.go` `TestExperiment_ExposureOutsideWindowAndUnknownFlag`

#### Scenario: Missing or oversized flag is rejected
- **WHEN** an admin calls `GetExperimentReadout` with an empty `flag`, then with a 65-character `flag`
- **THEN** both calls fail with `InvalidArgument` naming `flag`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/reports_test.go` "TestExperiment_FlagValidation"

#### Scenario: Inverted or oversized window is rejected
- **WHEN** an admin calls `GetExperimentReadout` with `from` after `to`, then with a window of 367 days
- **THEN** both calls fail with `InvalidArgument`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/reports_test.go` "TestExperiment_WindowValidation"

#### Scenario: Window of exactly 366 days is accepted
- **WHEN** an admin calls `GetExperimentReadout` with a window of exactly 366 days
- **THEN** the call succeeds
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/reports_test.go` "TestExperiment_WindowBoundaryAccepted"

#### Scenario: Non-admin cannot read a readout
- **WHEN** a caller without scope `admin` calls `GetExperimentReadout`
- **THEN** the call fails with `PermissionDenied`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/reports_test.go` "TestReports_NonAdminDenied"

#### Scenario: A cancelled order does not convert
- **WHEN** a logged-in visitor is exposed at T, pays an order at T + 1 day and cancels it
- **THEN** the variant has `exposed` 1 and `converted` 0
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/net_orders_test.go` `TestCancelledOrderDoesNotConvert`
