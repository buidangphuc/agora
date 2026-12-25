## ADDED Requirements

### Requirement: The check-in counts once per Vietnam day

`XuService.CheckIn` of `promotion` SHALL count on the day in Vietnam at the time of the call and SHALL store that date. A second check-in on the
same Vietnam day SHALL NOT earn xu and SHALL NOT change the streak. A check-in on the next Vietnam day SHALL raise the streak by 1.

#### Scenario: Vietnam day: A second check-in of one Vietnam morning earns no xu
- **WHEN** a buyer checks in at 2026-09-03T23:30:00Z and at 2026-09-04T00:30:00Z, 06:30 and 07:30 of one day in Vietnam
- **THEN** the second check-in earns 0 xu, the streak does not change from 1 and the stored date is 2026-09-04
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/xu_test.go` `TestCheckInCountsOncePerVietnamDay`

#### Scenario: Vietnam day: The streak continues over midnight in Vietnam
- **WHEN** a buyer checks in at 2026-09-04T16:59:00Z and at 2026-09-04T17:00:00Z
- **THEN** both check-ins earn xu and the streak is 2
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/xu_test.go` `TestCheckInStreakContinuesOverVietnamMidnight`

## REMOVED Requirements

### Requirement: A buyer checks in once per Vietnam day

**Reason**: The check-in is a call of `promotion` now and earns xu, not coins.

**Migration**: See the requirement "The check-in counts once per Vietnam day" and the capability `xu-account`.
