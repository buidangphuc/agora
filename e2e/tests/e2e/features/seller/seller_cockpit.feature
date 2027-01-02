@seller
Feature: Seller cockpit
  As a seller, I ship my orders and can use every seller page on a phone.

  # ── Orders ─────────────────────────────────────────────────────────────
  @needsSeller @needsOrder
  Scenario: Order detail shows the real order and shipping gives feedback
    Given a seeded seller is logged in
    When the seller opens the detail of their order
    Then printing the page shows the packing slip and no settlement card
    When the seller hands the order to the carrier
    Then a success toast appears and the stepper shows the order as shipped

  @needsSeller @needsOrder
  Scenario: The order list asks before it hands an order over
    Given a seeded seller is logged in
    When the seller asks to hand the order over from the order list
    Then a confirmation names the order and the order is not shipped yet
    When the seller confirms the hand-over in the list
    Then a success toast appears and the row offers no hand-over

  # ── Responsive 375px ───────────────────────────────────────────────────
  @needsSeller @needsOrder
  Scenario: No page-level horizontal scroll at 375px
    Given a seeded seller is logged in
    When the seller opens "/seller" at a 375px viewport
    Then the page has no horizontal scroll
    When the seller opens "/seller/products" at a 375px viewport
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
