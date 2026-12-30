## ADDED Requirements

### Requirement: ReplyToReview is forwarded at the edge
The gateway SHALL forward `EngagementService.ReplyToReview` to `engagement` in a single attempt with the principal of the caller. `engagement` decides who may reply.

#### Scenario: A reply reaches engagement once
- **WHEN** a signed-in seller replies through the gateway and `engagement` answers, or is unavailable
- **THEN** `engagement` receives exactly 1 call with the id of the seller
- **VERIFIED BY**: `edge/gateway/internal/edge/review_reply_test.go` `TestReplyIsForwardedOnceAsTheCaller`

#### Scenario: An unverifiable caller is refused at the edge
- **WHEN** the bearer token is not valid
- **THEN** the gateway returns `unauthenticated` and `engagement` receives no call
- **VERIFIED BY**: `edge/gateway/internal/edge/review_reply_test.go` `TestReplyWithABadTokenIsRefused`
