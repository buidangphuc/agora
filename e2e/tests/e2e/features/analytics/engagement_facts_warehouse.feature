@analytics
Feature: The warehouse stores engagement facts and their current state
  analytics consumes engagement.events into engagement_facts (one row per event_id) and
  derives favorites_current.
  (engagement-fact-events / engagement-facts)

  Scenario: A favourite that was removed is not current
    Given a seller with 2 published listings
    And a buyer "b1"
    When "b1" adds "L1" and "L2" to their favourites and then removes "L1"
    Then engagement_facts holds three rows for "b1" and favorites_current lists only "L2" for "b1"
