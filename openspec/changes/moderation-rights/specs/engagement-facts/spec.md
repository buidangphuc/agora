## MODIFIED Requirements

### Requirement: Listing rating changes are published as absolute values

`engagement` SHALL write a `ListingRatingChanged{listing_id, average_rating, review_count, changed_at}` fact, with
record key = listing id, in the same transaction as each write that changes a listing's rating summary: a successful
`CreateReview`, and a `HideReview` that moves a review from visible to hidden. Every such hide SHALL write one event, whether or not the
visible summary changed (values are absolute, so an unchanged summary is harmless). The values SHALL be computed in
that transaction with the rule of `GetListingRatingSummary` (verified purchases that are not hidden), so they equal
what `GetListingRatingSummary` returns once the write has committed; `average_rating` SHALL be 0 when
`review_count` is 0. A call that changes no state (duplicate review, hiding a hidden review, unknown review) SHALL
write no `ListingRatingChanged`. The payload SHALL carry no reviewer, review, seller or moderator identity and no
review text, and the envelope SHALL carry no principal. Writers on one listing SHALL be serialised by
`pg_advisory_xact_lock(hashtext(listing_id))` taken before the aggregate is read. Any future operation that unhides a review SHALL write the same fact. Facts SHALL be published to
`engagement.events` at least once and in `seq` order per listing key, inside the standard `EventEnvelope` with type
`platform.engagement.v1.ListingRatingChanged`.

#### Scenario: A new review publishes the new average and count

- **GIVEN** listing L has one verified review with rating 5
- **WHEN** a buyer with a delivered order reviews L with rating 2
- **THEN** a `ListingRatingChanged` envelope for L with `review_count` 2 and `average_rating` 3.5 appears on `engagement.events`, and `GetListingRatingSummary(L)` returns the same two numbers
- **VERIFIED BY**: `contexts/community/engagement/internal/store/listing_rating_event_test.go` `TestCreateReviewWritesListingRatingChanged`, `TestListingRatingChangedEnvelopeCarriesNoPersonalData`; `contexts/community/engagement/internal/events/relay_test.go` `TestRelayPublishesPerKeyInOrder`; `contexts/community/engagement/internal/app/app_test.go` `TestFactsQueuedWhileKafkaIsDownArePublishedOnce`; `contexts/catalog/search/internal/app/indexer_test.go` `TestRunIndexerAppliesRatingEventsFromTheEngagementTopic`

#### Scenario: Hiding a review lowers the published values

- **GIVEN** listing L has verified reviews with ratings 5 and 1
- **WHEN** a moderator hides the rating-1 review
- **THEN** a `ListingRatingChanged` envelope for L with `review_count` 1 and `average_rating` 5.0 appears on `engagement.events`, after the `ReviewHidden` of the same key
- **VERIFIED BY**: `engagement` `internal/store` `TestHideReviewWritesListingRatingChanged`

#### Scenario: Hiding the last review publishes zero

- **GIVEN** listing L has exactly one visible verified review
- **WHEN** a moderator hides it
- **THEN** a `ListingRatingChanged` envelope for L with `review_count` 0 and `average_rating` 0 appears on `engagement.events`
- **VERIFIED BY**: `engagement` `internal/store` `TestHideLastReviewPublishesZero`

#### Scenario: A call that changes nothing publishes no rating event

- **WHEN** a buyer submits a second review for the same order and listing (rejected as duplicate), and a moderator hides an already hidden review
- **THEN** no new `ListingRatingChanged` row exists in the outbox for that listing after either call
- **VERIFIED BY**: `engagement` `internal/store` `TestNoOpWritesPublishNoRatingEvent`

#### Scenario: A rejected review publishes no rating event

- **GIVEN** listing L has one visible verified review and a buyer has no eligible order for L
- **WHEN** that buyer calls `CreateReview` for L
- **THEN** the call is rejected with its existing error, `GetListingRatingSummary(L)` is unchanged, and no `ListingRatingChanged` row is written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestRejectedCreateReviewWritesNoRatingEvent`

#### Scenario: An unauthorised hide publishes no rating event

- **GIVEN** listing L has one visible verified review
- **WHEN** a caller without `review.hide` calls `HideReview` for it
- **THEN** the call is rejected with its existing error, the review stays visible, and no `ListingRatingChanged` row is written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestUnauthorisedHideReviewWritesNoRatingEvent`

#### Scenario: Concurrent reviews converge on the final summary

- **WHEN** two buyers review the same listing at the same time with ratings 5 and 1
- **THEN** the last `ListingRatingChanged` by `seq` for that listing has `review_count` 2 and `average_rating` 3.0
- **VERIFIED BY**: `engagement` `internal/store` `TestConcurrentReviewsConvergeOnFinalRating`

#### Scenario: Concurrent hides converge on the final summary

- **GIVEN** listing L has visible verified reviews with ratings 5, 3 and 1
- **WHEN** a moderator hides the rating-3 and rating-1 reviews at the same time
- **THEN** the last `ListingRatingChanged` by `seq` for L has `review_count` 1 and `average_rating` 5.0
- **VERIFIED BY**: `engagement` `internal/store` `TestConcurrentHidesConvergeOnFinalRating`

#### Scenario: A concurrent create and hide converge on the final summary

- **GIVEN** listing L has visible verified reviews with ratings 5 and 1
- **WHEN** a buyer creates a review with rating 3 while a moderator hides the rating-1 review
- **THEN** the last `ListingRatingChanged` by `seq` for L has `review_count` 2 and `average_rating` 4.0
- **VERIFIED BY**: `engagement` `internal/store` `TestConcurrentCreateAndHideConvergeOnFinalRating`

#### Scenario: The rating event carries no personal data

- **WHEN** a buyer reviews a listing with the text "rất tốt" and a moderator then hides that review with a reason
- **THEN** no `ListingRatingChanged` envelope carries a principal, and neither its payload nor any other envelope field contains the reviewer id, the moderator id, the review id, the seller id, the text "rất tốt" or the reason
- **VERIFIED BY**: `engagement` `internal/store` `TestListingRatingChangedEnvelopeCarriesNoPersonalData`

#### Scenario: A rating event written while Kafka is down is published later

- **WHEN** Redpanda is stopped, a buyer reviews a listing, and Redpanda is started again
- **THEN** one `ListingRatingChanged` envelope for that listing appears on `engagement.events` and its outbox row was never parked
- **VERIFIED BY**: `contexts/community/engagement/internal/app/app_test.go` `TestFactsQueuedWhileKafkaIsDownArePublishedOnce`
