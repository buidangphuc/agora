@seller
Feature: Seller cockpit
  As a seller, I ship my orders and can use every seller page on a phone.

  # ── Orders ─────────────────────────────────────────────────────────────
  @needsSeller @needsOrder
  Scenario: Order detail shows the real order and shipping gives feedback
    Given a seeded seller is logged in
    When the seller opens the detail of their order
    And the seller hands the order to the carrier
    Then a success toast appears and the stepper shows the order as shipped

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
