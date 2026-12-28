## ADDED Requirements

### Requirement: The procedures of documents and accounts are gated by their permission at the edge

The gateway SHALL forward `ListKycSubmissions` only with `kyc.view`, `GetKycDocumentUrl` only with `kyc.open_document`, `ReviewKyc` only with `kyc.decide`, `ListUsers` only with `user.view` and `SetUserStatus` only with `user.set_status`. The scope `admin` SHALL open none of them, and the policy map SHALL be the only gate of these procedures. `GetVerificationStatus` SHALL have no gate here, because a user reads the own status with it.

#### Scenario: Document and account edge: The gate of each procedure
- **WHEN** a visitor, a seller, a token with `admin` only and members with one permission each call the five procedures
- **THEN** the visitor gets HTTP 401, only the holder of the permission reaches the service, and all others get HTTP 403
- **VERIFIED BY**: `edge/gateway/internal/edge/kyc_user_policy_test.go` `TestDocumentAndAccountProceduresNeedTheirPermission`; `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`
