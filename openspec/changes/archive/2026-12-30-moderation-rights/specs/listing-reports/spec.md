## MODIFIED Requirements

### Requirement: Reporter identity is never exposed to the reported seller

No RPC reachable without `report.view` or `report.decide` SHALL return another user's `Report`. `ListReports` SHALL need `report.view` and `ResolveReport` `report.decide`, and the seller, who has neither, SHALL have no read path to `reporter_id`, `note` or the report status.

#### Scenario: Listing reports: Seller cannot list reports
- **WHEN** the seller of a reported listing, who has no `report.view`, calls ListReports with that listing id
- **THEN** the call returns `PermissionDenied` (403 at the edge) and the response carries no report
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListReportsSellerDenied`

#### Scenario: Listing reports: Seller cannot read reports end to end
- **WHEN** the seller of a reported listing calls ListReports through the gateway
- **THEN** the gateway returns `permission_denied` and the body contains neither the reporter id nor the note
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reports_test.go` `TestListReportsSellerDenied`
