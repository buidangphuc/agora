## MODIFIED Requirements

### Requirement: The admin sees how many xu are open

`GetXuLiability` SHALL answer the live xu of all users, the live xu that expire in the next 30 days, and the xu earned in the last 30 days by source. It SHALL need `xu.view` of a principal of type user. The page `/admin/xu` of the admin app SHALL show these numbers to `xu.view`, and SHALL say so when they cannot be read.

#### Scenario: XU-12 The report has sums only
- **WHEN** a member with `xu.view` calls `GetXuLiability`, and a principal with `admin` and `promotion.admin` calls it
- **THEN** the first gets the sums of live lots and of the last 30 days, and the second gets `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/xu_test.go` `TestXuLiabilityNeedsXuView`, `contexts/growth/promotion/internal/store/xu_pg_test.go` `TestXuLiabilitySumsLiveLotsAndRecentEarnings`
