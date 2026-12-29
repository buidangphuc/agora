## ADDED Requirements

### Requirement: The moderation procedures are gated by their permission at the edge

The gateway SHALL forward `ListModerationQueue` only with `moderation.view`, `ModerateListing` only with `moderation.decide`, `ListReports` only with `report.view`, `ResolveReport` only with `report.decide`, `ListHiddenReviews` only with `review.view`, and `HideReview` and `UnhideReview` only with `review.hide`. The scope `admin` SHALL open none of them.

#### Scenario: Moderation edge: The gate of each procedure
- **WHEN** a visitor, a seller, a token with `admin` only and members with one permission each call the seven procedures
- **THEN** the visitor gets HTTP 401, only the holder of the permission reaches the service, and all others get HTTP 403
- **VERIFIED BY**: `edge/gateway/internal/edge/moderation_policy_test.go` `TestModerationProceduresNeedTheirPermission`; `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`

## MODIFIED Requirements

### Requirement: HideReview is admin-gated and forwarded at the edge

The gateway SHALL forward `EngagementService.HideReview` to `engagement` and SHALL list `EngagementServiceHideReviewProcedure` in `adminProcedures` with `review.hide`, so that an anonymous caller is refused with `unauthenticated` and a verified caller without it, the scope `admin` alone included, with `permission_denied` before any upstream call. The forward SHALL be a single attempt (no retry).

#### Scenario: Anonymous caller is refused at the edge
- **WHEN** an anonymous client calls HideReview through the gateway
- **THEN** the gateway returns `unauthenticated` and `engagement` receives 0 calls
- **VERIFIED BY**: `gateway` `internal/edge` `TestHideReviewAnonymousUnauthenticated`

#### Scenario: Non-admin is refused at the edge
- **WHEN** a buyer without `review.hide` calls HideReview through the gateway
- **THEN** the gateway returns `permission_denied` and `engagement` receives 0 calls
- **VERIFIED BY**: `gateway` `internal/edge` `TestHideReviewNonAdminPermissionDenied`

#### Scenario: Admin call is forwarded once
- **WHEN** a caller with `review.hide` calls HideReview through the gateway and `engagement` returns `Unavailable`
- **THEN** `engagement` receives exactly 1 call and the client gets `unavailable`
- **VERIFIED BY**: `gateway` `internal/edge` `TestHideReviewForwardedOnceNoRetry`

#### Scenario: The admin procedure set is pinned
- **WHEN** the pinned-set test compares `adminProcedures` with the expected list
- **THEN** the list holds `EngagementServiceHideReviewProcedure` with `review.hide`
- **VERIFIED BY**: `gateway` `internal/edge` `TestAdminProceduresPinned`

#### Scenario: HideReview is not left unrouted
- **WHEN** the unrouted guard enumerates EngagementService procedures
- **THEN** `HideReview` is routed by the forwarder
- **VERIFIED BY**: `gateway` `internal/edge` `TestUnroutedGuardCoversHideReview`

### Requirement: UnhideReview and ListHiddenReviews are admin-gated and forwarded at the edge
The gateway SHALL forward both RPCs to `engagement` and SHALL list `UnhideReview` with `review.hide` and `ListHiddenReviews` with `review.view` in `adminProcedures`; the scope `admin` alone SHALL open neither. `UnhideReview` SHALL be a single attempt, as `HideReview`.

#### Scenario: An admin call reaches engagement
- **WHEN** a caller with `review.hide` and `review.view` calls UnhideReview and ListHiddenReviews through the gateway
- **THEN** `engagement` receives each call, and UnhideReview once also when it answers `Unavailable`
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_edge_unhidereview_test.go` `TestUnhideAndListHiddenAreForwarded`

#### Scenario: A caller without the admin scope is refused at the edge
- **WHEN** an anonymous client and a buyer call both RPCs
- **THEN** they get `unauthenticated` and `permission_denied`, and `engagement` receives no call
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_edge_unhidereview_test.go` `TestUnhideAndListHiddenAreRefused`
