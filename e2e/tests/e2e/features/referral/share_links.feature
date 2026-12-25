@buyer
Feature: Share links of a user
  Sharing the same listing again gives the same short link, its owner can delete it, and an invite
  link always stays (change share-link-lifecycle).

  Background:
    Given a seller with a stocked listing for referral orders
    And a sharing buyer "alice" with an invite link

  Scenario: A shared link is reused, deleted by its owner, and the invite stays
    When "alice" shares the listing twice
    Then both shares have the same short code
    And "alice" lists that link and the invite link
    When "alice" deletes that link
    Then the deleted code is not found and its short address leads to the home page
    And the invite link still leads to the sign-up page
