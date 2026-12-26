@seller
Feature: A seller who deletes the account leaves the marketplace
  identity erases the account after the cancel window, listing deletes the seller's listings and search
  drops them. The deletion is requested as the seller does it, so the environment needs a short
  ACCOUNT_DELETION_CANCEL_WINDOW. What listing deletes in each status is proved in its store tests.
  (change domain-seller-erasure, initiative trust-legal)

  Scenario: A deleted seller's listing leaves search and the catalogue
    Given an erasure seller "A" with a published listing "P1"
    And an erasure seller "B" with a published listing "BL"
    And the listing "P1" is findable in search
    And the listing "BL" is findable in search
    When the erasure seller "A" requests the account deletion and the cancel window passes
    Then within 60 seconds a search for the title of "P1" returns 0 results
    And GetListing for "P1" returns not_found
    And the erasure seller "A" cannot create a listing with the old token
    And the listing "BL" is findable in search
