@seller @needsSeller @needsListing
Feature: Delete a listing
  As a seller, I can delete my listing from the catalog.

  Scenario: Confirming the delete removes the row with a toast
    Given a seller owns a listing
    When the seller opens their listings
    And the seller starts deleting the listing
    And the seller confirms the deletion
    Then the success toast appears and the listing row is gone
