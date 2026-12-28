@seller
Feature: Seller onboarding in the seller app (seller-onboarding-ui, initiative p10-backend-gaps)
  A signed-in buyer who opens the seller app sees an onboarding screen instead of a dead end and can
  accept the seller terms. Accounts are fresh per scenario; the stored role and the recorded terms are
  read back through the gateway.

  Scenario: Seller onboarding UI: a buyer becomes a seller in the browser
    Given a freshly registered buyer for the users page
    And the buyer is signed in on the seller app
    When the buyer opens "/sell" on the seller app
    Then the onboarding button is shown
    When the buyer names the shop and clicks the onboarding button
    Then the browser ends on "/seller/new" with the new-listing form visible
    And the seller_session cookie carries listing.write
    And the seller_refresh cookie value is unchanged
    And the seller app shows no "Cần tài khoản Người Bán"
    And the gateway lists the buyer with the seller role
    And the ledger holds a SELLER_TERMS row with the seller terms version and source "seller_onboarding"
    When the buyer opens "/seller" on the seller app
    Then the seller centre renders
    And the onboarding button is not shown
    And the shop page of the buyer app shows the chosen shop name

  Scenario: Open a shop: In onboarding
    Given a freshly registered buyer for the users page
    And the buyer is signed in on the seller app
    When the buyer opens "/sell" on the seller app
    And the buyer names the shop and clicks the onboarding button
    Then the browser ends on "/seller/new" with the new-listing form visible
    And the shop exists with the chosen name, province and ward
    And the shop page of the buyer app shows the name and the province but no ward
