@buyer @search
Feature: Discovery routes - cards, grid, search, vouchers and the search bar
  ui-phase-discovery: the listing card and grid, real-data-only rendering, the URL-driven search
  page, vouchers and the search bar. Needs the local stack: listings are seeded through the gateway
  and waited for in the search index; every assertion is on the rendered page.

  # ── Listing card and grid ─────────────────────────────────────────────
  Scenario: Card reserves its image box
    Given listings with images are indexed under one keyword
    And the listing images load slowly
    When the buyer opens the search results while the images are still loading
    Then every card image container is already a 1:1 box
    And no card changes height when its image loads

  Scenario: Vouchers grid at 375px
    Given a voucher has been seeded via the gateway
    And the viewport is a 375px wide phone
    When the visitor opens the vouchers page
    Then voucher cards are one per row and the page does not scroll sideways

  # ── Search bar ────────────────────────────────────────────────────────
  Scenario: Submit navigates to search
    Given the "home" page is open
    When the visitor types "ao khoac" in the search bar and presses Enter
    Then the browser navigates to "/search?q=ao%20khoac"

  # ── Tracking ──────────────────────────────────────────────────────────
  Scenario: Attribution survives the Suspense rework
    Given a buyer with the home page open while recording tracking beacons
    When the recommendations row has streamed in, the buyer scrolls to it and clicks its first card
    Then both the impression and the click beacon carry placementId "home_feed"
