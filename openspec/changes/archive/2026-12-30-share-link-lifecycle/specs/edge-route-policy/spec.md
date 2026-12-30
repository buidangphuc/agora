## ADDED Requirements

### Requirement: The owner RPCs of share links are routed

`gateway` SHALL route `SharingService/ListMyShareLinks` and `SharingService/DeleteShareLink` to `referral` with the verified principal and without a scope gate; `referral` checks the owner. `ListMyShareLinks` SHALL be forwarded as a read. `DeleteShareLink` SHALL be forwarded as a write: one attempt, never retried.

#### Scenario: Share link edge: The caller reaches referral with the own principal
- **WHEN** a signed-in user calls both RPCs and sends a forged `x-principal-id`
- **THEN** `referral` receives each request once with the id of the token
- **VERIFIED BY**: `edge/gateway/internal/edge/sharing_owner_test.go` `TestShareLinkOwnerCallsCarryTheVerifiedPrincipal`

#### Scenario: Share link edge: A failed delete is not retried
- **WHEN** `referral` is unavailable while a user deletes a link
- **THEN** `referral` received exactly one call and the caller gets HTTP 503
- **VERIFIED BY**: `edge/gateway/internal/edge/sharing_owner_test.go` `TestAFailedShareLinkDeleteIsNotRetried`
