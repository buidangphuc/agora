@engagement
Feature: Listing rating changes are published as absolute values
  CreateReview and an effective HideReview write a ListingRatingChanged fact with the absolute
  average and count in the same transaction; it reaches engagement.events and equals
  GetListingRatingSummary. Rejected calls write nothing. Migration 0015 backfills reviewed
  listings. Everything runs through the gateway.
  Scenario names echo the spec scenario titles (engagement-listing-rating-events) so spec_sync
  can match them.

  Scenario: A new review publishes the new average and count
    Given a seller with a published listing "L1"
    And a buyer "b1" with a completed order of "L1"
    And a buyer "b2" with a completed order of "L1"
    And "b1" has reviewed "L1" with rating 5 from their completed order
    When "b2" reviews "L1" with rating 2 from their completed order
    Then a "ListingRatingChanged" envelope for "L1" with review count 2 and average 3.5 appears on engagement.events
    And GetListingRatingSummary of "L1" returns review count 2 and average 3.5
    And no "ListingRatingChanged" envelope for "L1" carries a principal
