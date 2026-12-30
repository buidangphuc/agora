## MODIFIED Requirements

### Requirement: Reports and reviews have two rights each

`engagement` SHALL ask a principal of type user for `report.view` in `ListReports`, `report.decide` in `ResolveReport`, `review.view` in `ListHiddenReviews` and `review.hide` in `HideReview` and `UnhideReview`. The scope `admin` alone SHALL open none of them, and a service SHALL open none of them. No report or review permission SHALL open a dispute call. The three calls that change something SHALL write their audit entry first for every caller.

#### Scenario: Report and review rights: One permission each
- **WHEN** a visitor, a buyer, a token with `admin` only, a service with all four names, and members with exactly one permission call the five RPCs
- **THEN** only the holder of the permission of the RPC gets an answer, the visitor gets `UNAUTHENTICATED` and all others `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/staff_access_test.go` `TestEachReportAndReviewCallNeedsItsPermission`

#### Scenario: Report and review rights: Audited
- **WHEN** a member closes a report, hides a review and shows it again, and again while `audit` is down
- **THEN** the first three write one entry each with the id of the member before the change, and the others are `UNAVAILABLE` and change nothing
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/staff_access_test.go` `TestStaffReportAndReviewCallsAreAuditedFirst`

#### Scenario: Report and review rights: Disputes stay with the owner
- **WHEN** a member with all six moderation permissions calls `ListDisputes`, `ResolveDispute` and `GetDispute` of others
- **THEN** each is refused as for a buyer
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/staff_access_test.go` `TestModeratorsDoNotOpenDisputes`
