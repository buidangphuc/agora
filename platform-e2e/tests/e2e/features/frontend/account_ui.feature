@buyer
Feature: Account and auth screens - forms, feedback, URL state and layout
  ui-phase-account: validated login/register forms, address-book mutations with feedback,
  referral, following, favorites and notifications. Needs the full stack (a signed-in buyer
  backed by the gateway); every assertion is on the rendered UI or on what the browser sent.

  Scenario: Pending submit is visible and inert
    Given a registered buyer account
    And the login page is open
    And the form submission is slowed down
    When the visitor signs in with that account and presses the submit button twice
    Then the submit button shows a spinner, is busy and keeps its width
    And exactly one login request was sent

  # ── Address book ──────────────────────────────────────────────────────
  Scenario: Adding an address
    Given a buyer is signed in on the addresses page
    And the form submission is slowed down
    When the buyer submits a valid address in the add modal
    Then the submit button is pending during the request
    And the modal closes, a success toast appears and the new address card is listed

  Scenario: Revoking a session
    Given a buyer signed in on this device and on another device
    And the form submission is slowed down
    When the buyer confirms "Thu hồi" on the other device's session
    Then the confirm button is pending, a success toast appears and that row shows "Đã thu hồi" without a Revoke button

  Scenario: Shop cards show the real shop name
    Given a buyer who follows a shop named "Cửa hàng Hoa Mai"
    When the buyer opens the following page
    Then the shop card shows "Cửa hàng Hoa Mai" and not "Shop #"

  Scenario: Collection management gives feedback
    Given a signed-in buyer on the favorites page
    And the form submission is slowed down
    When the buyer creates a collection "Danh sach moi"
    Then the create button is pending and disabled
    And a success toast appears and the new collection is listed

  Scenario: Test hooks are preserved
    Given a buyer subscribed to a "price_drop" alert on a seeded listing
    When the seller lowers the listing price
    Then a "price_drop" notification appears in the notifications center
    And each notification and alert-subscription row exposes its data-testid and a data-type

  # ── Loading, layout and tokens ────────────────────────────────────────
  Scenario: Skeleton matches the content
    Given a signed-in buyer
    When the buyer loads "/account/security" over a throttled network
    Then the measured layout shift of the page is 0

  Scenario: No horizontal scroll on mobile
    Given a signed-in buyer
    When each of the nine account and auth routes is rendered at 375px wide
    Then none of them is wider than 375px

  Scenario: Desktop layout
    Given a signed-in buyer
    When the buyer opens "/account/addresses" at 1280px wide
    Then the 240px menu column is visible to the left of the content
