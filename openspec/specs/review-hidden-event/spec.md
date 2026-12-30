# review-hidden-event Specification

## Purpose
Hiding a review publishes one ReviewHidden event on engagement.events in the same transaction as the hide.

## Requirements

### Requirement: Hiding a review publishes ReviewHidden in the same transaction

When `EngagementService.HideReview` hides a review, `engagement` SHALL, in the same database transaction as the hide, enqueue exactly one `ReviewHidden{review_id, listing_id, hidden_at}` outbox fact keyed by the listing id and published on `engagement.events` in the standard EventEnvelope. The fact SHALL NOT contain the moderator id, the hide reason, review text or any user id. Hiding an already hidden review SHALL enqueue nothing.

#### Scenario: Review hidden event: effective hide enqueues one fact
- **WHEN** a moderator hides a visible review through the repository against Postgres
- **THEN** exactly 1 outbox row of type `platform.engagement.v1.ReviewHidden` exists with key equal to the review's listing id and a payload whose `review_id`, `listing_id` and `hidden_at` equal the stored review row values
- **VERIFIED BY**: `engagement` `internal/store` `TestHideReviewEnqueuesReviewHidden`

#### Scenario: Review hidden event: payload carries no moderator data
- **WHEN** a review is hidden with admin id "admin-1" and reason "spam link"
- **THEN** the serialized fact contains neither "admin-1" nor "spam link" and has only fields 1 to 3 set
- **VERIFIED BY**: `engagement` `internal/store` `TestReviewHiddenFactOmitsAdminAndReason`

#### Scenario: Review hidden event: fact and hide are atomic
- **WHEN** the outbox insert fails while a moderator hides a review
- **THEN** HideReview returns an error and the review row still has `hidden_at` NULL (0 hidden rows, 0 outbox rows)
- **VERIFIED BY**: `engagement` `internal/store` `TestHideReviewRollsBackWhenEnqueueFails`

#### Scenario: Review hidden event: re-hide emits nothing new
- **WHEN** a moderator hides a review that is already hidden
- **THEN** HideReview returns success, `hidden_at`, `hidden_by` and `hide_reason` are unchanged and the outbox still holds exactly 1 `ReviewHidden` row for that review
- **VERIFIED BY**: `engagement` `internal/store` `TestHideReviewTwiceEnqueuesOnce`

#### Scenario: Review hidden event: concurrent hides emit once
- **WHEN** two moderators hide the same visible review concurrently
- **THEN** the outbox holds exactly 1 `ReviewHidden` row for that review
- **VERIFIED BY**: `engagement` `internal/store` `TestHideReviewConcurrentEnqueuesOnce`

#### Scenario: Review hidden event: unknown review emits nothing
- **WHEN** a moderator calls HideReview with a review id that does not exist
- **THEN** the call returns `NotFound` and the outbox gains 0 rows
- **VERIFIED BY**: `engagement` `internal/store` `TestHideReviewUnknownEnqueuesNothing`

#### Scenario: Review hidden event: audit failure emits nothing
- **WHEN** a moderator calls HideReview while the `audit` write fails or no audit upstream is configured
- **THEN** HideReview returns `Unavailable`, the review stays visible and the outbox gains 0 rows
- **VERIFIED BY**: `engagement` `internal/engagement` `TestHideReviewAuditFailureNoFact`

#### Scenario: Review hidden event: non-admin cannot trigger a fact
- **WHEN** a buyer, a seller or an anonymous caller calls HideReview
- **THEN** the call is refused with `permission_denied` or `unauthenticated` and the outbox gains 0 rows
- **VERIFIED BY**: `engagement` `internal/rpc` `TestHideReviewNonAdminNoFact`

#### Scenario: Review hidden event: existing hide behaviour is preserved
- **WHEN** a moderator hides a review and then lists the listing's reviews and summaries
- **THEN** the review is absent from the list, both rating summaries exclude it, and one `review.hide` audit event was written before the hide
- **VERIFIED BY**: `engagement` `internal/rpc` `TestHideReviewHidesFromList` and `TestHideReviewUpdatesSummaries` (existing, unchanged)

### Requirement: ReviewHidden is observable on engagement.events and recorded by analytics

With the e2e stack running, a moderator hide through the gateway SHALL produce one `ReviewHidden` envelope on `engagement.events` and `analytics` SHALL record a `review_hidden` event for it.

#### Scenario: Review hidden event: admin hide appears on engagement.events
- **WHEN** a moderator hides a buyer's review through the gateway
- **THEN** within 30 s exactly one `ReviewHidden` envelope for that review id and its listing id appears on `engagement.events`, keyed by the listing id, and its payload does not contain the hide reason
- **VERIFIED BY**: `contexts/community/engagement/internal/store/review_hide_fact_test.go` `TestHideReviewEnqueuesReviewHiddenOnce`, `TestReviewHiddenFactOmitsAdminAndReason`; `contexts/community/engagement/internal/events/relay_test.go` `TestRelayPublishesPerKeyInOrder`

#### Scenario: Review hidden event: repeated hide publishes nothing new
- **WHEN** a moderator hides the same review twice through the gateway
- **THEN** exactly one `ReviewHidden` envelope for that review appears on `engagement.events`
- **VERIFIED BY**: `contexts/community/engagement/internal/store/review_hide_fact_test.go` `TestHideReviewTwiceEnqueuesOnce`

#### Scenario: Review hidden event: a buyer cannot hide a review
- **WHEN** a buyer calls HideReview through the gateway
- **THEN** the gateway returns 403 permission_denied (not a moderator, missing scope) and no `ReviewHidden` envelope for that review appears on `engagement.events` within 10 s
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_hide_test.go` `TestHideReviewNonAdminPermissionDenied`

#### Scenario: Review hidden event: analytics records review_hidden
- **WHEN** a moderator hides a review through the gateway
- **THEN** within 30 s `analytics` holds one `review_hidden` record for that review id and listing id, using the query surface defined by `analytics-review-hidden`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/engagement_test.go` `TestEngagementFactFromEnvelopeReviewHidden`; `contexts/analytics/analytics/internal/warehouse/duckdb/duckdb_test.go` `TestReviewHiddenIdempotent`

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
