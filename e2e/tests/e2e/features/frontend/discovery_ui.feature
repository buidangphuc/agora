@buyer @search
Feature: Discovery routes - card layout and the home feed
  ui-phase-discovery: the image box of the listing card and new products in the home feed. Needs
  the local stack: listings are seeded through the gateway and waited for in the search index.

  # ── Listing card and grid ─────────────────────────────────────────────
  Scenario: Card reserves its image box
    Given listings with images are indexed under one keyword
    And the listing images load slowly
    When the buyer opens the search results while the images are still loading
    Then every card image container is already a 1:1 box
    And no card changes height when its image loads

  # ── Home feed ─────────────────────────────────────────────────────────
  Scenario: A new product is in the home feed
    Given a seller has just published a new product
    When a guest opens the home page
    Then the new product has a card under "Sản phẩm mới"
