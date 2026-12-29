## ADDED Requirements

### Requirement: The moderation procedures are gated by their permission at the edge

The gateway SHALL forward `ListModerationQueue` only with `moderation.view`, `ModerateListing` only with `moderation.decide`, `ListReports` only with `report.view`, `ResolveReport` only with `report.decide`, `ListHiddenReviews` only with `review.view`, and `HideReview` and `UnhideReview` only with `review.hide`. The scope `admin` SHALL open none of them.

#### Scenario: Moderation edge: The gate of each procedure
- **WHEN** a visitor, a seller, a token with `admin` only and members with one permission each call the seven procedures
- **THEN** the visitor gets HTTP 401, only the holder of the permission reaches the service, and all others get HTTP 403
- **VERIFIED BY**: `edge/gateway/internal/edge/moderation_policy_test.go` `TestModerationProceduresNeedTheirPermission`; `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`
