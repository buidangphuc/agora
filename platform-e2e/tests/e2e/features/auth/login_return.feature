@auth @buyer
Feature: Login returns the shopper to where they were (frontend-login-return)
  As a shopper sent to the login page by a protected page or a purchase button
  I want to land back on the page I came from after signing in
  So that I do not lose my place, without ever being redirected off-site

  Scenario: Successful login returns to the requested page
    Given a registered buyer for return-to-page
    When the buyer opens the login page with returnUrl "/listing/abc?variant=v2" and signs in
    Then the browser lands on "/listing/abc?variant=v2"

  Scenario: Guest opening a protected page is sent to login with its path
    When an anonymous visitor requests "/account/orders/o-9"
    Then the visitor is on the login page with returnUrl "/login?returnUrl=%2Faccount%2Forders%2Fo-9"
    Given a registered buyer for return-to-page
    When an anonymous visitor requests "/favorites"
    And the buyer signs in on the login page that opened
    Then the browser lands on "/favorites"

  Scenario: Guest buy-now goes to login, then lands on the PDP
    Given a published listing with variants and a guest on its page with the 256GB variant selected
    And a registered buyer for return-to-page
    When the guest clicks Mua ngay while recording page visits
    Then the guest is on the login page for the listing with the selected variant
    When the buyer signs in on the login page that opened
    Then the browser lands on the listing page with the selected variant
    And checkout was never visited
    And no add-to-cart call was issued after login
    And the buyer's cart is empty
