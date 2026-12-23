@auth @handoff
Feature: Cross-app hand-off on the buyer and seller apps
  As a user signed in on one app
  I want the other app to open signed in after one confirmation click
  So that I never see a second login form and a forged link cannot sign me in as someone else

  Scenario: POST redeems and redirects without the code
    Given a signed-in buyer
    And a fresh seller-target code of the buyer
    When the confirmation form of the seller app is submitted from its own origin with next "/seller/orders"
    Then the response is a 303 to "/seller/orders"
    And the response sets seller_session and seller_refresh cookies
    And the response has Referrer-Policy "no-referrer"
    And the Location contains no code

  Scenario: Buyer to seller signed in
    Given a signed-in buyer who is a seller on the buyer app
    When the buyer clicks the seller channel link
    And the browser reaches the seller app confirmation page
    And the buyer clicks the confirmation button
    Then the browser ends on a seller app page without a login form
    And the seller_session cookie is set and the URL holds no code

  Scenario: Seller to buyer signed in
    Given a signed-in seller on the seller app
    When the seller clicks the link to the buyer storefront
    And the browser reaches the buyer app confirmation page
    And the buyer clicks the confirmation button
    Then the browser ends on the buyer app signed in
    And the session cookie is set and the URL holds no code

  Scenario: Reused link shows the login form
    Given a signed-in buyer
    And a fresh seller-target code of the buyer
    And the hand-off link is opened and confirmed in a browser
    When the same hand-off URL is opened in a fresh browser context
    Then the seller app shows its login form and sets no seller_session cookie
