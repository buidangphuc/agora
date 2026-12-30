## ADDED Requirements

### Requirement: The seller of a review answers it once
`EngagementService.ReplyToReview(review_id, body)` SHALL store one reply per review. It SHALL need the scope `engagement:write`, and the caller SHALL be the seller stored on the review. The body SHALL have 1 to 500 characters after trimming and SHALL pass the check of review texts. A second reply SHALL return `AlreadyExists`, and no RPC SHALL change a reply. ListReviews SHALL return the reply with its review. A hidden review SHALL refuse a reply like an unknown one, hide its reply, and show it again when it is shown again.

#### Scenario: Seller reply: The reply is listed with the review
- **WHEN** the seller of a review replies
- **THEN** the call returns the reply, and ListReviews returns the review with its body and time for every caller
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_reply_test.go` `TestSellerReplyIsListedWithTheReview`

#### Scenario: Seller reply: Another caller is refused
- **WHEN** another seller, the buyer or an anonymous caller replies, or the review has no stored seller
- **THEN** the call returns `PermissionDenied`, or `Unauthenticated` for the anonymous caller, and nothing is stored
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_reply_test.go` `TestOnlyTheSellerOfTheReviewReplies`

#### Scenario: Seller reply: Invalid bodies are refused
- **WHEN** the body is empty, only spaces, has 501 characters or holds a phone number
- **THEN** the call returns `InvalidArgument`, with the reason `REVIEW_TEXT_REFUSED` for the phone number, and 500 characters are accepted
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_reply_test.go` `TestReplyBodyLimits`

#### Scenario: Seller reply: Two parallel replies store one
- **WHEN** the seller sends two replies at the same time
- **THEN** one is stored and the other returns `AlreadyExists`
- **VERIFIED BY**: `contexts/community/engagement/internal/store/review_reply_test.go` `TestParallelRepliesStoreOne`

#### Scenario: Seller reply: A hidden review hides its reply
- **WHEN** a review with a reply is hidden and shown again, and a hidden review gets a reply
- **THEN** the reply leaves and returns with the review, and the new reply is refused with `NotFound`
- **VERIFIED BY**: `contexts/community/engagement/internal/store/review_reply_test.go` `TestReplyFollowsTheVisibilityOfTheReview`
