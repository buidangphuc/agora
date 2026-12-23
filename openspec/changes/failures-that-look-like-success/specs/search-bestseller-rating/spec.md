## MODIFIED Requirements

### Requirement: The indexer sets sold count and rating from source events

The team-search indexer SHALL consume `order.events/ListingSalesChanged` and `engagement.events/ListingRatingChanged`
and SHALL set `sold_count`, or `rating_avg` and `review_count`, on the listing's search document by partial update,
using the event's absolute values. It SHALL apply an event only when its `changed_at` is newer than the one already
stored for that field group, so a redelivered or older event changes nothing. For a listing whose document does not
exist yet it SHALL keep the values as pending and merge them when the listing is first upserted. It SHALL ignore an event for a deleted listing whose `changed_at` is not later than the deletion time, and SHALL keep one with a later `changed_at` as pending values to merge on the listing's next upsert, and SHALL reject an event with an empty `listing_id`, a negative `sold_count` or
`review_count`, an `average_rating` outside 0 to 5, or no `changed_at` by returning a permanent error so that it is
parked on the DLQ at once without retries, leaving the document untouched. An index failure SHALL still be retried.

#### Scenario: BR-1 A sales event sets the sold count within 30 seconds

- **GIVEN** a published listing L is indexed with `sold_count` 0
- **WHEN** `ListingSalesChanged{listing_id: L, sold_count: 5}` is published to `order.events`
- **THEN** within 30 seconds a `SearchListings` call that returns L carries `sold_count` 5 on the hit of L
- **VERIFIED BY**: `team-search` tests and `platform-e2e` `search/search_best_selling_rating.feature` "A sales event sets the sold count within 30 seconds"

#### Scenario: BR-2 A rating event sets the average and the review count

- **GIVEN** a published listing L is indexed
- **WHEN** `ListingRatingChanged{listing_id: L, average_rating: 4.5, review_count: 2}` is published to `engagement.events`
- **THEN** within 30 seconds the hit of L carries `rating_avg` 4.5 and `review_count` 2
- **VERIFIED BY**: `team-search` tests and `platform-e2e` `platform-e2e/tests/e2e/features/search/search_best_selling_rating.feature` `A sales event sets the sold count within 30 seconds`

#### Scenario: BR-3 A later lower sold count replaces the earlier value

- **GIVEN** L has `sold_count` 5 from an event at time T1
- **WHEN** `ListingSalesChanged{sold_count: 3}` with `changed_at` T2 later than T1 is published
- **THEN** within 30 seconds the hit of L carries `sold_count` 3
- **VERIFIED BY**: `team-search` tests and `platform-e2e` `contexts/catalog/search/internal/index/projection_integration_test.go` `TestIT_BR3_BR4_SalesLaterValueReplacesOlderAndEqualIsNoop`, `contexts/catalog/search/internal/events/projection_test.go` `TestSalesHandler_BR3_ZeroAndLowerValuesAreForwardedForTheIndexGuard`

#### Scenario: BR-4 A redelivered or older event changes nothing

- **GIVEN** L has `sold_count` 5 from an event at T2
- **WHEN** `ListingSalesChanged{sold_count: 9}` with `changed_at` T1 earlier than T2 is published, and the T2 event is delivered again
- **THEN** the hit of L still carries `sold_count` 5 after 30 seconds
- **VERIFIED BY**: `team-search` tests and `platform-e2e` `contexts/catalog/search/internal/index/projection_integration_test.go` `TestIT_BR3_BR4_SalesLaterValueReplacesOlderAndEqualIsNoop`, `contexts/catalog/search/internal/events/projection_test.go` `TestSalesHandler_BR1_AppliesAbsoluteValueAtChangedAtNanos`

#### Scenario: BR-5 Values for a not-yet-indexed listing are merged on creation

- **GIVEN** a listing id L that has no search document
- **WHEN** `ListingSalesChanged{sold_count: 4}` and `ListingRatingChanged{average_rating: 4, review_count: 1}` for L are published, and then a `ListingChanged` CREATED for L (published) is published
- **THEN** within 30 seconds the hit of L carries `sold_count` 4, `rating_avg` 4 and `review_count` 1, and between the events and the creation a search for the keyword of L's future title returns no hit and the total does not count L
- **VERIFIED BY**: `team-search` tests and `platform-e2e` `contexts/catalog/search/internal/app/indexer_test.go` `TestRunIndexerAppliesRatingEventsFromTheEngagementTopic`, `contexts/catalog/search/internal/index/projection_integration_test.go` `TestIT_BR5_MergeOnUpsertKeepsPendingValuesAndClearsPendingAt`

#### Scenario: BR-6 A listing update does not reset the projected values

- **GIVEN** L has `sold_count` 5 and `rating_avg` 4.5
- **WHEN** a `ListingChanged` UPDATED for L with a new title is published
- **THEN** within 30 seconds the hit of L carries the new title and still `sold_count` 5 and `rating_avg` 4.5
- **VERIFIED BY**: `team-search` tests and `platform-e2e` `contexts/catalog/search/internal/index/projection_integration_test.go` `TestIT_BR6_ListingUpdateKeepsProjectedValues`, `contexts/catalog/search/internal/events/listing_test.go` `TestListingEventHandler_CreatedAtOnlyFromCreated`

#### Scenario: BR-7 A malformed event is parked and not applied

- **WHEN** a `ListingSalesChanged` with `sold_count` -1 is published to `order.events` and a `ListingRatingChanged` with `average_rating` 7 is published to `engagement.events`, for a published listing L
- **THEN** within 60 seconds on the e2e stack (the handler returns a permanent error, so the indexer consumer dead-letters the record without a retry) the first record is on `search-indexer.order.events.dlq` and the second on `search-indexer.engagement.events.dlq`, and L's `sold_count` and `rating_avg` are unchanged
- **VERIFIED BY**: `contexts/catalog/search/internal/events` unit tests for the new handlers and `platform-e2e` `contexts/catalog/search/internal/app/indexer_test.go` `TestRunIndexerParksMalformedSalesAndRatingEvents`, `contexts/catalog/search/internal/events/projection_test.go` `TestSalesHandler_BR7_BR7a_MalformedEventReturnsErrorAndIsNotApplied`, `contexts/catalog/search/internal/events/projection_test.go` `TestRatingHandler_BR7_BR7a_MalformedEventReturnsErrorAndIsNotApplied`

#### Scenario: BR-7a An event with an empty listing id or no changed_at is parked

- **WHEN** a `ListingSalesChanged` with an empty `listing_id` and a `ListingRatingChanged` for a published listing L with no `changed_at` are published
- **THEN** within 60 seconds on the e2e stack both reach their `search-indexer.<topic>.dlq` topic without a retry and L's `rating_avg` is unchanged
- **VERIFIED BY**: `contexts/catalog/search/internal/events` unit tests and `platform-e2e` `contexts/catalog/search/internal/events/projection_test.go` `TestRatingHandler_BR7_BR7a_MalformedEventReturnsErrorAndIsNotApplied`, `contexts/catalog/search/internal/events/projection_test.go` `TestSalesHandler_BR7_BR7a_MalformedEventReturnsErrorAndIsNotApplied`

#### Scenario: BR-4a An event with the same changed_at as the stored one changes nothing

- **GIVEN** L has `rating_avg` 4.5 and `review_count` 2 from an event at T
- **WHEN** a `ListingRatingChanged{average_rating: 1, review_count: 9}` with `changed_at` exactly T is published
- **THEN** the hit of L still carries `rating_avg` 4.5 and `review_count` 2 after 30 seconds
- **VERIFIED BY**: `contexts/catalog/search/internal/events` unit tests "equal changed_at is a no-op"

#### Scenario: BR-8 An event not later than the delete is ignored

- **GIVEN** listing L was deleted from the index (tombstoned) at time T
- **WHEN** `ListingSalesChanged{sold_count: 2}` and `ListingRatingChanged{average_rating: 4, review_count: 1}` for L with `changed_at` earlier than T are published
- **THEN** L stays absent from search results, totals and facets after 30 seconds, and a later `ListingChanged` CREATED for L with `occurred_at` after T shows `sold_count` 0 and `review_count` 0
- **VERIFIED BY**: `contexts/catalog/search/internal/events` unit tests and `platform-e2e` `contexts/catalog/search/internal/index/projection_integration_test.go` `TestIT_BR8_EventNotLaterThanTombstoneIsIgnored`

#### Scenario: BR-8a A listing recreated after a delete takes the pending values

- **GIVEN** L was deleted and tombstoned at time T
- **WHEN** a newer `ListingChanged` CREATED for L arrives after `ListingSalesChanged{sold_count: 6}` and `ListingRatingChanged{average_rating: 5, review_count: 1}` for L were published with `changed_at` later than T
- **THEN** within 30 seconds the hit of L carries `sold_count` 6, `rating_avg` 5 and `review_count` 1, as with a new listing
- **VERIFIED BY**: `contexts/catalog/search/internal/index` integration test "recreate after delete merges pending values"
