## ADDED Requirements

### Requirement: EngagementService exposes ReplyToReview
`EngagementService` SHALL declare `ReplyToReview(ReplyToReviewRequest{review_id, body}) returns (ReplyToReviewResponse{reply})`, and `Review` SHALL carry the optional field `reply` of type `ReviewReply{body, created_at}`. The reply SHALL NOT name the account of the seller.

#### Scenario: The reply messages have the agreed fields
- **WHEN** the compiled descriptors are read
- **THEN** the RPC, the request, the response and `ReviewReply` have exactly these fields, and `Review.reply` is field 12
- **VERIFIED BY**: `contracts/platform/engagement/v1/reviewreply_contract_test.go` `TestReplyContractShape`

#### Scenario: A seller id in the reply is an error
- **WHEN** a field of `ReviewReply` or the request holds `seller` or `user` in its name
- **THEN** the contract test fails
- **VERIFIED BY**: `contracts/platform/engagement/v1/reviewreply_contract_test.go` `TestReplyContractShape`
