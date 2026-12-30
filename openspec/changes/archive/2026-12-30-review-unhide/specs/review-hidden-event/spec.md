## ADDED Requirements

### Requirement: Showing a review again publishes ReviewUnhidden in the same transaction
When `UnhideReview` shows a hidden review, `engagement` SHALL, in the same database transaction, enqueue one `ReviewUnhidden{review_id, listing_id, unhidden_at}` fact and one `ListingRatingChanged` fact, both keyed by the listing id. `ReviewUnhidden` SHALL carry no admin id, reason, review text or user id. Showing a visible review SHALL enqueue nothing.

#### Scenario: Showing a review enqueues one fact and the new rating
- **WHEN** an admin shows a hidden review, and then shows it again
- **THEN** the outbox gains one `ReviewUnhidden` row with the review and the listing and one `ListingRatingChanged` row with the rating from before the hide, and nothing for the second call
- **VERIFIED BY**: `contexts/community/engagement/internal/store/review_unhide_test.go` `TestUnhideReviewEnqueuesOneFactAndTheOldRating`

#### Scenario: A failed enqueue keeps the review hidden
- **WHEN** the outbox insert fails while an admin shows a review
- **THEN** UnhideReview returns an error, and the review is still hidden with its reason
- **VERIFIED BY**: `contexts/community/engagement/internal/store/review_unhide_test.go` `TestUnhideReviewRollsBackWhenEnqueueFails`

#### Scenario: An unknown review to show is an error
- **WHEN** the review id does not exist
- **THEN** the repository returns `ErrReviewNotFound` and the outbox gains no row
- **VERIFIED BY**: `contexts/community/engagement/internal/store/review_unhide_test.go` `TestUnhideUnknownReview`

### Requirement: A later moderation action has the later time
`hidden_at` and `unhidden_at` SHALL be read from the database clock after the lock of the listing is taken, so that of two actions on one review the later one never carries the earlier time.

#### Scenario: An action that waited for the lock is stamped after the wait
- **WHEN** a hide or an unhide waits for the lock of its listing, which an open transaction holds
- **THEN** its time is not earlier than the moment the lock was released
- **VERIFIED BY**: `contexts/community/engagement/internal/store/review_unhide_test.go` `TestModerationTimeIsTakenAfterTheLock`

#### Scenario: An action without a wait error keeps its order
- **WHEN** a review is hidden, shown and hidden again
- **THEN** each of the three facts carries a later time than the one before
- **VERIFIED BY**: `contexts/community/engagement/internal/store/review_unhide_test.go` `TestModerationTimesIncrease`
