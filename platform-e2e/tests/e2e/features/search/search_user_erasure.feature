@search
Feature: An erased user's saved searches are deleted
  team-search consumes identity.events in its own consumer group and deletes every saved search
  of the user a UserErased event names, and no saved search of another user.
  (listing-stock-and-tracking-integrity / search-user-erasure)

  Scenario: Saved searches are gone end to end
    Given a buyer "U" with a saved search
    And a buyer "O" with a saved search
    When a UserErased event for "U" is produced
    Then within 60 seconds "U" has no saved searches
    And "O" still has 1 saved search
