@seller @seller_terms_consent
Feature: Seller onboarding links the seller terms and records acceptance (change frontend-legal-pages)

  Scenario: Accepting seller terms records a ledger row
    Given a freshly registered buyer for the users page
    And the buyer is signed in on the seller app
    When the buyer opens "/seller/new" on the seller app
    And the buyer clicks the onboarding button
    Then the browser ends on "/seller/new" with the new-listing form visible
    And the ledger holds a SELLER_TERMS row with the seller terms version and source "seller_onboarding"
