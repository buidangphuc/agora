@seller
Feature: Seller cockpit
  As a seller, I work in a consistent cockpit: a collapsible sidebar (a Drawer on a phone), a Workplace
  dashboard, URL-driven tables, a validated listing studio and clear empty / error / not-found states.

  @needsSeller
  Scenario: Navigation opens as a Drawer at 375px
    Given a seeded seller is logged in
    When the seller opens the seller workplace at a 375px viewport
    And the seller taps the menu button
    Then a navigation dialog lists the seller links and no sidebar is shown inline
    When the seller chooses "Quản lý đơn hàng" in the drawer
    Then the browser is on "/seller/orders" and the drawer is closed

  # ── Orders ─────────────────────────────────────────────────────────────
  @needsSeller @needsOrder
  Scenario: Order detail shows the real order and shipping gives feedback
    Given a seeded seller is logged in
    When the seller opens the detail of their order
    Then the detail shows the recipient and the item of that order
    When the seller hands the order to the carrier
    Then a success toast appears and the stepper shows the order as shipped

  # ── Shop profile ───────────────────────────────────────────────────────
  @needsSeller
  Scenario: Saving a new shop name is reflected on the storefront
    Given a seeded seller is logged in
    When the seller saves the shop name "Nhà Sách An Nhiên"
    Then a success toast confirms the shop name
    And the public shop page shows "Nhà Sách An Nhiên"

  # ── Responsive 375px ───────────────────────────────────────────────────
  @needsSeller @needsOrder
  Scenario: No page-level horizontal scroll at 375px
    Given a seeded seller is logged in
    When the seller opens "/seller" at a 375px viewport
    Then the page has no horizontal scroll
    When the seller opens "/seller/orders" at a 375px viewport
    Then the page has no horizontal scroll
    When the seller opens their order detail at a 375px viewport
    Then the page has no horizontal scroll

  @needsSeller
  Scenario: Form actions stay reachable on mobile
    Given a seeded seller is logged in
    When the seller scrolls the new listing form to the middle at 375px
    Then the Save button is still visible in the sticky bottom bar
