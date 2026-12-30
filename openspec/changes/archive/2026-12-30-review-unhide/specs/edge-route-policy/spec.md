## ADDED Requirements

### Requirement: UnhideReview and ListHiddenReviews are admin-gated and forwarded at the edge
The gateway SHALL forward both RPCs to `engagement` and SHALL list them in `adminProcedures`. `UnhideReview` SHALL be a single attempt, as `HideReview`.

#### Scenario: An admin call reaches engagement
- **WHEN** an admin calls UnhideReview and ListHiddenReviews through the gateway
- **THEN** `engagement` receives each call, and UnhideReview once also when it answers `Unavailable`
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_edge_unhidereview_test.go` `TestUnhideAndListHiddenAreForwarded`

#### Scenario: A caller without the admin scope is refused at the edge
- **WHEN** an anonymous client and a buyer call both RPCs
- **THEN** they get `unauthenticated` and `permission_denied`, and `engagement` receives no call
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_edge_unhidereview_test.go` `TestUnhideAndListHiddenAreRefused`
