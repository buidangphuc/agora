## ADDED Requirements

### Requirement: Admins show a hidden review again with an audited reason
`EngagementService.UnhideReview` SHALL be callable only by an authenticated caller holding the `admin` scope. It SHALL validate `review_id` and `reason` (1-500 characters after trimming), write one `audit` event with `action=review.unhide`, `target_type=review`, the review id, the admin's user id and `metadata` holding `reason` and `listing_id`, and only then clear `hidden_at`, `hidden_by` and `hide_reason`. The review SHALL return to ListReviews and to both rating summaries. A visible review SHALL be left as it is, without an audit event.

#### Scenario: Showing a review restores the list and the ratings
- **WHEN** an admin hides the 1-star review among verified reviews of 5, 3 and 1 stars and shows it again
- **THEN** ListReviews returns the three reviews, and the listing and shop summaries return to average 3.0 of 3
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_unhide_test.go` `TestUnhideReviewRestoresTheListAndTheRatings`

#### Scenario: The audit event of a shown review
- **WHEN** an admin shows a hidden review with the reason "  wrong hide  "
- **THEN** one audit event is written with action `review.unhide`, the review, the admin, the listing and the reason "wrong hide", and the reason is in no log line
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_unhide_test.go` `TestUnhideReviewIsAudited`

#### Scenario: Audit failure leaves the review hidden
- **WHEN** `audit` returns an error during UnhideReview
- **THEN** the call returns `Unavailable` and the review stays hidden
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_unhide_test.go` `TestUnhideReviewAuditDownKeepsTheReviewHidden`

#### Scenario: Showing a visible review changes nothing
- **WHEN** an admin shows a review that is visible
- **THEN** the call returns OK and no audit event is written
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_unhide_test.go` `TestUnhideVisibleReviewIsANoOp`

#### Scenario: Invalid requests to show a review are refused
- **WHEN** the review id is empty or unknown, or the reason is empty, only spaces or has 501 characters
- **THEN** the call returns `InvalidArgument`, or `NotFound` for an unknown id, and no audit event is written
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_unhide_test.go` `TestUnhideReviewRefusesInvalidRequests`

#### Scenario: Only an admin shows or lists hidden reviews
- **WHEN** a buyer, a seller or an anonymous caller calls UnhideReview or ListHiddenReviews
- **THEN** the call returns `PermissionDenied`, or `Unauthenticated` for the anonymous caller, before validation, and the review stays hidden
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/gates_test.go` `TestAdminRpcsDenyNonAdminBeforeValidation`

### Requirement: Admins list the hidden reviews of a listing
`EngagementService.ListHiddenReviews` SHALL return the hidden reviews of one listing to a caller holding the `admin` scope, the latest hide first, in pages like ListReviews, each with `hidden_at` and the hide reason. It SHALL NOT return who hid a review. ListReviews SHALL keep leaving hidden reviews out for every caller.

#### Scenario: Hidden reviews are listed with the time and the reason
- **WHEN** a listing has two hidden reviews and one visible review, and another listing has a hidden one
- **THEN** an admin gets the two hidden reviews, the latest hide first, with time and reason and without a moderator, one per page when the page size is 1
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_unhide_test.go` `TestListHiddenReviews`; `contexts/community/engagement/internal/store/review_unhide_test.go` `TestListHiddenReviewsNewestHideFirst`

#### Scenario: An invalid request for hidden reviews is refused
- **WHEN** the listing id is empty, or the page cursor is not a number
- **THEN** the call returns `InvalidArgument`
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_unhide_test.go` `TestListHiddenReviewsRefusesInvalidRequests`
