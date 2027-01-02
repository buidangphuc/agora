@engagement @buyer
Feature: Favourite hearts show what is saved (buyer-favourite-state)
  As a buyer I see which listings I saved, and a guest is asked to sign in.

  Scenario: A saved listing has a full heart and a click empties it
    Given a searchable listing for the hearts
    And a signed-in buyer who saved that listing
    When the buyer opens the search results with that listing
    Then the heart of the listing is full and at least 44 px
    When the buyer clicks the heart of the listing
    Then the removal is told and the listing is not among the saved ones

  Scenario: A guest who clicks a heart signs in and comes back
    Given a searchable listing for the hearts
    And a registered buyer for return-to-page
    When an anonymous visitor opens the search results with that listing
    And the visitor clicks the empty heart of the listing
    And the buyer signs in on the login page that opened
    Then the browser is back on the search results with that listing
    And no favourite message is shown
