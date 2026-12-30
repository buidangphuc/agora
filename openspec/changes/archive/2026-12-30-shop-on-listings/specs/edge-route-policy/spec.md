## ADDED Requirements

### Requirement: Featured products are routed at the edge

The gateway SHALL forward `ListFeaturedListings` as a read, also for visitors, and `SetFeaturedListings` as a change that is sent once. A visitor SHALL be refused on the change.

#### Scenario: Featured edge: Visitor and seller
- **WHEN** a visitor calls both, and a seller sets the list while `listing` answers `unavailable`
- **THEN** the visitor reads and gets HTTP 401 on the change, and the change of the seller reaches `listing` once
- **VERIFIED BY**: `edge/gateway/internal/edge/featured_test.go` `TestFeaturedProductsAtTheEdge`; `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`
