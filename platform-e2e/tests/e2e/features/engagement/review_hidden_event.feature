@engagement
Feature: Hiding a review is published as a ReviewHidden fact
  An effective admin hide enqueues one ReviewHidden fact in the same transaction; it reaches
  engagement.events and the analytics warehouse without moderator data. A repeated or refused
  hide publishes nothing. Everything runs through the gateway.
  Scenario names echo the spec scenario titles (engagement-review-hidden-event) so spec_sync
  can match them.

  Scenario: Review hidden event: analytics records review_hidden
    Given a seller with a published listing "L1"
    And a buyer "b1" with a completed order of "L1"
    And "b1" has reviewed "L1" with rating 2 from their completed order
    And an admin
    When the admin hides the review of "b1" with the reason "spam link"
    Then the hide call succeeds
    And exactly one "ReviewHidden" envelope for the review of "b1" and "L1" appears on engagement.events
    And that "ReviewHidden" envelope does not contain "spam link"
    And within 30 seconds the warehouse holds one review_hidden record for the review of "b1" and "L1"
