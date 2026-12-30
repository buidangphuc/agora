# review-integrity Specification

## Purpose
Only a buyer with a completed order can review, once per order and listing, and ratings count only verified, non-hidden reviews.

## Requirements

### Requirement: A review requires the caller's completed order

`EngagementService.CreateReview` SHALL require a non-empty `order_id` and SHALL store a review only when `order` reports that order as belonging to the caller, in status `ORDER_STATUS_COMPLETED`, and containing `listing_id`. The stored review SHALL have `verified_purchase=true` and the order's `seller_id`. An ineligible order SHALL return `FailedPrecondition` with one fixed message regardless of which condition failed.

#### Scenario: Completed order is reviewed
- **WHEN** a buyer calls CreateReview with rating 5 for a listing contained in the buyer's COMPLETED order
- **THEN** the response review has `verified_purchase=true` and ListReviews for the listing returns it
- **VERIFIED BY**: `engagement` `internal/engagement` `TestCreateReviewVerifiedStoresVerified`

#### Scenario: Empty order id is rejected
- **WHEN** a buyer calls CreateReview with an empty `order_id`
- **THEN** the call returns `InvalidArgument` and no review row exists
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateReviewEmptyOrderInvalidArgument`

#### Scenario: Ineligible order returns one message
- **WHEN** a buyer calls CreateReview with an order that is not COMPLETED, belongs to another buyer, does not contain the listing, or does not exist
- **THEN** each call returns `FailedPrecondition` with the identical message text and no review row is written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateReviewIneligibleOrderSingleMessage`

#### Scenario: Anonymous caller cannot review
- **WHEN** an anonymous caller calls CreateReview
- **THEN** the call returns `Unauthenticated` and the order verifier is not called
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateReviewAnonymousUnauthenticated`

#### Scenario: Rating boundary values
- **WHEN** a buyer with an eligible order calls CreateReview with rating 0, then 6, then 1, then (on a second listing in the order) 5
- **THEN** ratings 0 and 6 return `InvalidArgument` with no row, and ratings 1 and 5 are stored
- **VERIFIED BY**: `engagement` `internal/engagement` `TestCreateReviewRatingBounds`

### Requirement: CreateReview fails closed when order cannot answer

When the order verifier returns an error or times out, `CreateReview` SHALL return `Unavailable`, SHALL store no row, and SHALL enqueue no `ReviewCreated` event. A review SHALL never be stored as unverified by `CreateReview`. The verifier SHALL always exist: `UPSTREAM_ORDER_ADDR` is required by the settings in every `ENV`, so a service without an `order` address does not start and no code path stores or skips verification for lack of a client.

#### Scenario: Verifier returns an error
- **WHEN** `order` returns an error for GetOrder during CreateReview
- **THEN** the call returns `Unavailable`, the reviews table has 0 new rows and the outbox has 0 new `ReviewCreated` rows
- **VERIFIED BY**: `engagement` `internal/engagement` `TestCreateReviewVerifierErrorUnavailable`

#### Scenario: Verifier times out
- **WHEN** `order` does not answer within the SDK's fixed 2 s bound
- **THEN** the call returns `Unavailable` within 2 s plus 500 ms and 0 rows are written
- **VERIFIED BY**: `engagement` `internal/upstream` `TestVerifyPurchaseTimeoutIsError`, `internal/engagement` `TestCreateReviewVerifierErrorUnavailable`

#### Scenario: No order upstream configured
- **WHEN** the service starts with `UPSTREAM_ORDER_ADDR` empty
- **THEN** `Load` returns an error that names `UPSTREAM_ORDER_ADDR` and no server is built
- **VERIFIED BY**: `engagement` `internal/config` `TestLoadRefusesEmptyOrderAddr`

#### Scenario: Upstream not-found is not an outage
- **WHEN** `order` answers `NotFound` for the order id
- **THEN** the call returns `FailedPrecondition` (not `Unavailable`) and 0 rows are written
- **VERIFIED BY**: `engagement` `internal/upstream` `TestVerifyPurchaseNotFoundIsIneligible`

### Requirement: One verified review per order and listing

The system SHALL enforce at most one verified review per (`order_id`, `listing_id`) with a partial unique index `WHERE verified_purchase`. A second CreateReview for the same pair SHALL return `AlreadyExists`. Unverified rows SHALL NOT be limited by it.

#### Scenario: Duplicate review is refused
- **WHEN** a buyer calls CreateReview twice for the same order and listing
- **THEN** the second call returns `AlreadyExists` and exactly 1 row exists for the pair
- **VERIFIED BY**: `engagement` `internal/store` `TestPGCreateReviewDuplicateOrderListing`

#### Scenario: Concurrent duplicates yield one row
- **WHEN** 10 CreateReview calls for the same order and listing run in parallel
- **THEN** exactly 1 succeeds, 9 return `AlreadyExists`, and exactly 1 `ReviewCreated` outbox row exists
- **VERIFIED BY**: `engagement` `internal/store` `TestPGCreateReviewConcurrentDuplicates`

#### Scenario: Same order, different listing is allowed
- **WHEN** a buyer reviews two different listings from one COMPLETED order
- **THEN** both calls succeed
- **VERIFIED BY**: `engagement` `internal/engagement` `TestCreateReviewSameOrderTwoListings`

#### Scenario: Unverified rows may share an order and listing
- **WHEN** unverified rows sharing an (order, listing) pair, including empty `order_id`, are stored next to a verified one
- **THEN** all those rows are stored and no unique violation occurs
- **VERIFIED BY**: `engagement` `internal/store` `TestUnverifiedReviewsMayShareOrderAndListing`

### Requirement: Ratings count verified, non-hidden reviews only

`GetListingRatingSummary` and `GetShopRatingSummary` SHALL compute `average_rating`, `review_count` and the star breakdown only from reviews with `verified_purchase=true` and `hidden_at IS NULL`. `ListReviews` SHALL return every non-hidden review (verified or legacy unverified), SHALL never return a hidden review, and its `page.total` SHALL count all non-hidden reviews matching the rating filter. The Postgres and in-memory repositories SHALL return identical results.

#### Scenario: Listing summary ignores unverified reviews
- **WHEN** a listing has verified reviews of 5 and 3 stars and one legacy unverified 1-star review
- **THEN** GetListingRatingSummary returns `average_rating` 4.0, `review_count` 2 and a breakdown of one 5-star and one 3-star
- **VERIFIED BY**: `engagement` `internal/store` `TestPGRatingSummaryVerifiedOnly`

#### Scenario: Shop summary applies the same rule
- **WHEN** a seller's listings hold verified reviews of 5 and 3 stars, one hidden verified 1-star review and one unverified 1-star review
- **THEN** GetShopRatingSummary returns `average_rating` 4.0 and `review_count` 2
- **VERIFIED BY**: `engagement` `internal/store` `TestPGShopSummaryVerifiedNonHidden`

#### Scenario: Listing with no verified reviews
- **WHEN** a listing without any verified review has only an unverified review
- **THEN** GetListingRatingSummary returns `review_count` 0 and `average_rating` 0
- **VERIFIED BY**: `engagement` `internal/store` `TestRatingSummaryNoVerifiedIsZero`

#### Scenario: ListReviews shows legacy reviews
- **WHEN** ListReviews runs for the listing with 2 verified and 1 unverified non-hidden review
- **THEN** the response holds 3 reviews, `page.total` is 3, and the unverified one has `verified_purchase=false`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListReviewsIncludesUnverifiedExcludesHidden`

#### Scenario: Hidden review is excluded from the list and the total
- **WHEN** a listing has reviews A (5 stars), B (5 stars, hidden) and C (3 stars), and ListReviews runs unfiltered and with rating filter 5
- **THEN** the unfiltered response holds A and C with `page.total` 2, and the filter-5 response holds only A with `page.total` 1
- **VERIFIED BY**: `engagement` `internal/store` `TestPGListReviewsExcludesHidden`

#### Scenario: In-memory repository matches Postgres
- **WHEN** the same fixture (verified, unverified and hidden reviews across two listings of one seller) runs on both repositories
- **THEN** list, total, listing summary and shop summary results are equal
- **VERIFIED BY**: `engagement` `internal/store` `TestReviewRepoParity`

### Requirement: ReviewCreated is emitted only for stored verified reviews

`CreateReview` SHALL enqueue `ReviewCreated` in the same transaction as the stored review, and SHALL enqueue nothing when the call is refused for any reason.

#### Scenario: Stored review emits one event
- **WHEN** a buyer creates a verified review
- **THEN** exactly one `ReviewCreated` outbox row exists with that review id, listing id, seller id and rating
- **VERIFIED BY**: `engagement` `internal/store` `TestOutboxReviewCreated`

#### Scenario: Refused review emits nothing
- **WHEN** CreateReview is refused with `Unavailable`, `FailedPrecondition`, `InvalidArgument` or `AlreadyExists`
- **THEN** the outbox row count does not change
- **VERIFIED BY**: `engagement` `internal/engagement` `TestCreateReviewRefusedWritesNoOutbox`

### Requirement: API-level journeys prove the rule end to end

The e2e suite SHALL cover the review rules through the gateway using a shared completed-order fixture.

#### Scenario: Review from a completed order, end to end
- **WHEN** a buyer completes an order through the gateway and reviews the listing with that order id
- **THEN** ListReviews shows the review with `verified_purchase=true` and the listing summary `review_count` is 1
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/review_integrity_ui.feature` `Review from a completed order still works`; `contexts/community/engagement/internal/store/pgtest_review_test.go` `TestPGRatingSummaryVerifiedOnly`; `contexts/community/engagement/internal/rpc/reviews_hide_test.go` `TestHideReviewUpdatesSummaries`

#### Scenario: Second review for the same order is refused, end to end
- **WHEN** the same buyer submits a second review for the same order and listing through the gateway
- **THEN** the gateway returns `already_exists`
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/errors_test.go` `TestCreateReviewDuplicateKeepsMessage`; `contexts/community/engagement/internal/store/pgtest_review_test.go` `TestPGCreateReviewDuplicateOrderListing`

#### Scenario: Review without an order is refused, end to end
- **WHEN** a buyer submits a review with an empty order id through the gateway
- **THEN** the gateway returns `invalid_argument`
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/engagement_test.go` `TestCreateReviewEmptyOrderInvalidArgument`

#### Scenario: Review of an order that is not completed is refused, end to end
- **WHEN** a buyer submits a review with an order still in a non-COMPLETED status
- **THEN** the gateway returns `failed_precondition`
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/engagement_test.go` `TestCreateReviewIneligibleOrderSingleMessage`; `contexts/community/engagement/internal/upstream/order_test.go` `TestVerifyPurchaseIneligibleClasses_NotFoundIsNotAnOutage`

#### Scenario: Summary reflects verified reviews, end to end
- **WHEN** two buyers review one listing with 5 and 3 stars from their own COMPLETED orders through the gateway
- **THEN** GetListingRatingSummary through the gateway returns `average_rating` 4.0 and `review_count` 2
- **VERIFIED BY**: `contexts/community/engagement/internal/store/pgtest_review_test.go` `TestPGRatingSummaryVerifiedOnly`

#### Scenario: Legacy unverified review is listed but excluded from stars, end to end
- **WHEN** a listing has 1 verified review of 5 stars and 1 legacy unverified review of 1 star (seeded by direct SQL)
- **THEN** ListReviews through the gateway returns both with `page.total` 2, and the listing summary returns `average_rating` 5.0 and `review_count` 1
- **VERIFIED BY**: `contexts/community/engagement/internal/store/pgtest_review_test.go` `TestPGRatingSummaryVerifiedOnly`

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

### Requirement: Review text holds no contact details and no banned word
`CreateReview` SHALL refuse a comment that holds a Vietnamese phone number, also one written with spaces, dots or hyphens, a link, an email address or a word of the list `internal/textcheck/words.txt`, with `InvalidArgument` and the reason `REVIEW_TEXT_REFUSED` of the domain `engagement`. Words SHALL match whole and with their accents, in any case. The check SHALL run before the order is asked for, SHALL store nothing and SHALL NOT log the text. Reviews stored before are not checked again.

#### Scenario: Contact details and banned words are refused
- **WHEN** a text holds a phone number that is plain, spaced, dotted or with +84, a link, an email address or a listed word
- **THEN** the check refuses it
- **VERIFIED BY**: `contexts/community/engagement/internal/textcheck/textcheck_test.go` `TestRefusedTexts`

#### Scenario: Prices, sizes, dates and order numbers are accepted
- **WHEN** a text holds a price, a list of sizes, a date with a time, an order number or a word that differs from a listed one by an accent or is a part of another word
- **THEN** the check accepts it
- **VERIFIED BY**: `contexts/community/engagement/internal/textcheck/textcheck_test.go` `TestAcceptedTexts`

#### Scenario: A review with a phone number is refused
- **WHEN** a buyer with a completed order sends a comment with a phone number
- **THEN** the call returns `InvalidArgument` with the reason `REVIEW_TEXT_REFUSED`, no review is stored, `order` is not asked and the comment is in no log line
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_text_test.go` `TestReviewWithAPhoneNumberIsRefused`

### Requirement: A posted review cannot be changed by its buyer
No RPC SHALL change the rating, the comment or the photos of a stored review. A second review for the same order and listing SHALL be refused, as today.

#### Scenario: No RPC edits a review
- **WHEN** the methods of `EngagementService` are listed
- **THEN** none updates, edits or deletes a review, and a second CreateReview for the same order returns `AlreadyExists` and leaves the first one as it was
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_text_test.go` `TestNoCallChangesAPostedReview`

#### Scenario: A second review is an error
- **WHEN** a buyer sends another rating for the same order and listing
- **THEN** the call is refused with `AlreadyExists`
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_text_test.go` `TestNoCallChangesAPostedReview`
