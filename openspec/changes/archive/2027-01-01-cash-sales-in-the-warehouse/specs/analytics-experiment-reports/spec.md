## MODIFIED Requirements

### Requirement: Experiment readout
WHEN an admin calls `AnalyticsQueryService.GetExperimentReadout` with a `flag`, THE SYSTEM SHALL return one `ExperimentVariantRow` per variant exposed in `[from, to]`, counting each visitor once in the variant of their first exposure, `converted` as visitors with an order in `order_facts_net` whose order time (`ordered_at`: the payment of an online order, the placement of a cash order) is within 7 days after that exposure, `rate = converted / exposed` and a 95% Wilson interval computed in `analytics`, and `window_days` 7. The variant `unassigned` SHALL be excluded.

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
- **WHEN** a caller without permission `insight.view` calls `GetExperimentReadout`
- **THEN** the call fails with `PermissionDenied`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/reports_test.go` "TestReports_NonAdminDenied"

#### Scenario: A cancelled order does not convert
- **WHEN** a logged-in visitor is exposed at T, pays an order at T + 1 day and cancels it
- **THEN** the variant has `exposed` 1 and `converted` 0
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/net_orders_test.go` `TestCancelledOrderDoesNotConvert`

#### Scenario: Cash sales: A cash order placed before the exposure does not convert
- **WHEN** a visitor places a cash order at T - 1 day, is first exposed at T and confirms the receipt at T + 2 days, and another is exposed at T, places one at T + 6 days and confirms it at T + 10 days
- **THEN** the first is exposed and not converted, and the second is converted
- **VERIFIED BY**: `contexts/analytics/analytics/internal/query/reports_test.go` `TestExperiment_ACashOrderConvertsByItsPlacement`
