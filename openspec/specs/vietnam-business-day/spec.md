# vietnam-business-day Specification

## Purpose
Defines the business day of the marketplace: a calendar day in Vietnam (UTC+7) for revenue, forecasts, cohorts, the seller ranges and the daily check-in, while stored times stay UTC.

## Requirements

### Requirement: A business day is a calendar day in Vietnam

The revenue days, the forecast days, the cohort days and weeks and the check-in day SHALL be calendar days in `Asia/Ho_Chi_Minh`,
which is UTC+7 all year. A week SHALL start on Monday. Stored and transmitted times SHALL stay instants in UTC; only the cut into
days uses Vietnam time. Go services SHALL take the day and the Monday from `packages/go/pkg/vntime`. There SHALL be no setting for the
time zone. The technical days that stay UTC SHALL be listed with their reason in the README of `analytics`.

#### Scenario: Vietnam day: The day changes at 17:00 UTC and not at midnight UTC
- **WHEN** the day is taken of 2026-09-01T16:59:59Z, 2026-09-01T17:00:00Z and 2026-09-02T00:00:00Z
- **THEN** the days are 2026-09-01, 2026-09-02 and 2026-09-02, so the day does not change at midnight UTC, also when the same instants are given in another time zone
- **VERIFIED BY**: `packages/go/pkg/vntime/vntime_test.go` `TestDayChangesAtMidnightInVietnam`

#### Scenario: Vietnam day: The week starts on Monday in Vietnam
- **WHEN** the Monday is taken of Sunday 2026-08-09T16:59:59Z and of Sunday 2026-08-09T17:00:00Z
- **THEN** the results are 2026-08-03 and 2026-08-10
- **VERIFIED BY**: `packages/go/pkg/vntime/vntime_test.go` `TestMondayStartsTheWeekInVietnam`

### Requirement: A buyer checks in once per Vietnam day

`EngagementService.CheckIn` SHALL count on the day in Vietnam at the time of the call and SHALL store that date. A second check-in on the
same Vietnam day SHALL NOT earn coins and SHALL NOT change the streak. A check-in on the next Vietnam day SHALL raise the streak by 1.

#### Scenario: Vietnam day: A second check-in of one Vietnam morning earns no coins
- **WHEN** a buyer checks in at 2026-09-03T23:30:00Z and at 2026-09-04T00:30:00Z, 06:30 and 07:30 of one day in Vietnam
- **THEN** the second check-in earns 0 coins, the streak does not change from 1 and the stored date is 2026-09-04
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/loyalty_test.go` `TestCheckInCountsOncePerVietnamDay`

#### Scenario: Vietnam day: The streak continues over midnight in Vietnam
- **WHEN** a buyer checks in at 2026-09-04T16:59:00Z and at 2026-09-04T17:00:00Z
- **THEN** both check-ins earn coins and the streak is 2
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/loyalty_test.go` `TestCheckInStreakContinuesOverVietnamMidnight`

### Requirement: The range of the seller analytics is whole Vietnam days

The ranges `7d`, `30d` and `90d` of `/seller/analytics` SHALL cover that many Vietnam days, the current one included. A request for a range
SHALL start at midnight in Vietnam of its first day, so the first day is never cut. The day of a revenue row SHALL be compared as a date.

#### Scenario: Vietnam day: Seven days are shown at any hour
- **WHEN** a seller opens the 7-day range at 06:30 and at 23:30 in Vietnam on 2026-10-10
- **THEN** both show the days 2026-10-04 to 2026-10-10, and 2026-10-03 is not shown
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/analyticsRange.test.ts` `shows exactly 7 Vietnam days at %s`

#### Scenario: Vietnam day: The first day of a range is requested in full
- **WHEN** the 7-day window is computed at 06:30 and at 23:30 in Vietnam on 2026-10-10
- **THEN** it starts at 2026-10-03T17:00:00Z, midnight of 2026-10-04 in Vietnam, and ends at the current moment
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/analyticsRange.test.ts` `starts the window at Vietnam midnight of the first day at %s`
