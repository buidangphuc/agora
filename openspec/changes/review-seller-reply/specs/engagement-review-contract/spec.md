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

## MODIFIED Requirements

### Requirement: Review rule comments with unchanged wire

The proto SHALL document the review rules in comments only, without changing any field number, name or type: `CreateReviewRequest.order_id` is "required: a COMPLETED order of the caller containing listing_id" (empty is `InvalidArgument`, ineligible `FailedPrecondition`, duplicate for the same order and listing `AlreadyExists`, order service unavailable `Unavailable`); `Review.verified_purchase` is "true for every review created after q2; false = legacy, excluded from ratings"; `review_count` in `GetListingRatingSummaryResponse` and `GetShopRatingSummaryResponse` is "verified, non-hidden reviews".

#### Scenario: Change is backward compatible
- **WHEN** `buf breaking --against` the committed HEAD runs on the proto
- **THEN** it exits 0 with no findings
- **VERIFIED BY**: `make contract-breaking`

#### Scenario: Existing messages keep their wire shape
- **WHEN** the descriptors of `CreateReviewRequest`, `Review`, `GetListingRatingSummaryResponse` and `GetShopRatingSummaryResponse` are compared before and after the change
- **THEN** every field keeps its name, number and type (`order_id = 4`, `verified_purchase = 11`, `review_count = 3` in both summaries) and no field is added or removed but `Review.reply` (12)
- **VERIFIED BY**: Go descriptor assertion in `hidereview_roundtrip_test.go` (tasks 2.1) plus `make contract-breaking`

#### Scenario: Wire-breaking edit is rejected
- **WHEN** a field number, name or type of any of the four commented fields is changed or removed
- **THEN** `buf breaking` fails and the check does not pass
- **VERIFIED BY**: `make contract-breaking` plus the descriptor assertion in `hidereview_roundtrip_test.go` (tasks 2.1, 1.4)

#### Scenario: Rule comments are present
- **WHEN** a reader opens the four commented fields in the proto
- **THEN** each carries the exact rule text above
- **VERIFIED BY**: four-string comment assertion (reads the proto file and checks each rule text) in `hidereview_roundtrip_test.go` (tasks 2.1)
