## ADDED Requirements

### Requirement: The referral reward queue is routed and gated on admin at the edge

`gateway` SHALL route `ReferralService/ListHeldRewards` and `ReferralService/ResolveHeldReward` to `referral` and SHALL require the scope `admin` on both before forwarding. An anonymous caller SHALL receive `unauthenticated` (HTTP 401) and a verified caller without `admin` SHALL receive `permission_denied` (HTTP 403); in both cases `referral` SHALL receive no call. `ListHeldRewards` SHALL be forwarded as a read. `ResolveHeldReward` SHALL be forwarded as a write: one attempt, never retried.

#### Scenario: Referral review edge: Anonymous and buyer callers are refused
- **WHEN** a request without a token and a logged-in buyer each call both RPCs through the gateway
- **THEN** the gateway answers HTTP 401 to the first and HTTP 403 to the second, and `referral` receives no call
- **VERIFIED BY**: `edge/gateway/internal/edge/referral_review_test.go` `TestReferralReviewNeedsTheAdminScope`

#### Scenario: Referral review edge: An admin call reaches referral once
- **WHEN** an admin calls both RPCs and `referral` answers, and calls the resolve again while `referral` is unavailable
- **THEN** each request arrives unchanged with the admin's principal id, and the failed resolve arrives exactly once
- **VERIFIED BY**: `edge/gateway/internal/edge/referral_review_test.go` `TestReferralReviewForwardsTheAdminPrincipalOnce`

#### Scenario: Referral review edge: The policy entries are pinned
- **WHEN** the pinned-set test compares `adminProcedures` with the expected list
- **THEN** the list contains both procedures with the scope `admin`
- **VERIFIED BY**: `edge/gateway/internal/edge/policy_test.go` `TestAdminProceduresPinnedSet`
