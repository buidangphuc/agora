@engagement @buyer
Feature: Follow feed from seller listings
  As a buyer who follows a seller, I see that seller's newly published listings
  in my follow feed, newest first, without refreshing anything by hand.

  # The listing reaches the feed asynchronously: team-domain emits
  # ListingChanged on listing.events and team-engagement consumes it into the
  # follow-feed source, so the feed assertions poll with a timeout.

  Scenario: A listing published by a followed seller appears in the buyer's feed
    Given a buyer who follows a seller
    When the seller publishes a listing
    Then the listing appears in the buyer's follow feed
