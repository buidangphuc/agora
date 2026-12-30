# engagement-facts Specification

## Purpose
Defines which engagement state changes (favourites, follows, review ratings) `engagement` publishes as facts
through its transactional outbox, and how `analytics` stores them and derives the current state.

## Requirements

### Requirement: Engagement state changes are published as facts

`engagement` SHALL write a fact in the same transaction as each of these state changes:
- `FavoriteAdded` for `AddFavorite` and `FavoriteRemoved` for `RemoveFavorite`, both carrying user and listing;
- `SellerFollowed` for `FollowSeller` and `SellerUnfollowed` for `UnfollowSeller`, both carrying user and seller;
- `ReviewCreated` for `CreateReview`, carrying user, listing, seller and rating, and no review text.

A call that changes no state SHALL write no fact, for example adding an existing favourite or removing a missing one.
Facts SHALL be published in write (`seq`) order for each record key (two concurrent transactions on one key can commit in the opposite order) to `engagement.events` inside the standard `EventEnvelope`;
facts with different keys carry no order guarantee between them. The envelope's principal SHALL be the caller and its
`type` SHALL be the payload's full name. The record key SHALL be the listing id, or the seller id for follows. A fact
SHALL be published at least once, even if Kafka is down when it is written, and a broker outage SHALL NOT park it.

#### Scenario: Favouriting a listing publishes a fact

- **WHEN** a logged-in buyer adds a listing to their favourites through the gateway
- **THEN** one `FavoriteAdded` envelope for that buyer and listing appears on `engagement.events`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/engagement_test.go` `TestEngagementFactFromEnvelope`; `contexts/community/engagement/internal/events/relay_test.go` `TestFactReachesTopicWithinTwoSeconds`; `contexts/community/engagement/internal/store/facts_pg_test.go` `TestFactsWrittenWithTheChange`, `TestRepeatedFavouriteWritesOneFact`

#### Scenario: Removing a favourite publishes a removal

- **WHEN** the buyer then removes that favourite
- **THEN** a `FavoriteRemoved` envelope for that buyer and listing follows it on `engagement.events`, after the `FavoriteAdded` of the same key
- **VERIFIED BY**: `engagement` `internal/events` `TestRelayPublishesPerKeyInOrder`

#### Scenario: A repeated favourite publishes nothing new

- **WHEN** a buyer adds the same listing to their favourites twice
- **THEN** exactly one `FavoriteAdded` envelope for that buyer and listing appears on `engagement.events`
- **VERIFIED BY**: `engagement` `internal/store` `TestRepeatedFavouriteWritesOneFact`

#### Scenario: A review publishes its rating without its text

- **WHEN** a buyer with a delivered order reviews the listing with rating 4 and the text "rất tốt"
- **THEN** a `ReviewCreated` envelope with rating 4, the listing and its seller appears on `engagement.events`, and the
  payload does not contain "rất tốt"
- **VERIFIED BY**: `engagement` `internal/events` `TestFactRowBuildsEnvelope`

#### Scenario: A fact written while Kafka is down is published later

- **WHEN** Redpanda is stopped, a buyer follows a seller, and Redpanda is started again
- **THEN** one `SellerFollowed` envelope for that buyer and seller appears on `engagement.events` and its outbox row was never parked
- **VERIFIED BY**: `engagement` `internal/events` `TestRelayTransientErrorsNeverPark`

#### Scenario: Facts of different keys carry no mutual order

- **WHEN** a buyer favourites listing `L1` and follows seller `S1` in two transactions
- **THEN** both envelopes appear on `engagement.events` exactly once, and only the order within key `L1` and within key `S1` is asserted
- **VERIFIED BY**: `engagement` `internal/events` `TestRelayOrderIsPerKeyOnly`

### Requirement: The warehouse stores engagement facts and their current state

`analytics` SHALL consume `engagement.events` into `engagement_facts`, keeping one row per `event_id`, with `fact`,
`user_id`, `listing_id`, `seller_id`, `rating`, `occurred_at` and `ingested_at`. An undecodable record SHALL go to
`engagement.events.analytics.dlq` and SHALL NOT stop consumption. The view `favorites_current` SHALL list the
(user, listing) pairs whose latest favourite fact is an add. The view `follows_current` SHALL list the (user, seller)
pairs whose latest follow fact is a follow.

#### Scenario: A favourite that was removed is not current

- **WHEN** a buyer adds two listings to their favourites and then removes the first one
- **THEN** `engagement_facts` holds three rows for the buyer, and `favorites_current` lists only the second listing for
  the buyer
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/warehouse_rows_test.go` `TestARemovedFavouriteLeavesThreeFactsAndOneCurrentRow`

#### Scenario: A follow appears in the current follows

- **WHEN** a buyer follows a seller
- **THEN** `follows_current` lists that buyer and seller
- **VERIFIED BY**: `contexts/community/engagement/internal/store/facts_pg_test.go` `TestFollowEnqueuesSellerKeyedFact`; `contexts/analytics/analytics/internal/events/engagement_test.go` `TestEngagementFactFromEnvelope`; `contexts/analytics/analytics/internal/warehouse/duckdb/duckdb_test.go` `TestFavoritesAndFollowsCurrentViews`

#### Scenario: A malformed engagement record is dead-lettered

- **WHEN** a malformed record is produced to `engagement.events`, followed by a buyer favouriting a listing
- **THEN** the malformed record appears on `engagement.events.analytics.dlq`, and the favourite still reaches
  `engagement_facts`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/kafka_test.go` `TestMalformedEngagementRecordIsDeadLetteredAndGroupMovesOn`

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
