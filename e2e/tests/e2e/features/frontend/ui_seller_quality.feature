@seller
Feature: Seller pages - layout shift, images, primary action, tokens and tracking
  OpenSpec change ui-phase-seller. Server markup is read over HTTP with the seller's session;
  layout shift comes from the browser's layout-shift entries; the funnel is read through the
  gateway as the seller.

  Scenario: Skeleton matches the page footprint
    Given a d2 seller has 3 published listings
    When the d2 seller opens the workplace from the wallet page while the data is slow
    Then a skeleton with the KPI row and table rows shows first and the page then replaces it without a layout shift

  Scenario: Impression, click and attribution events still fire
    Given a d2 seller has a listing and a buyer views it in the browser
    When the buyer opens the listing page and adds the product to the cart
    Then the page emitted view and add to cart events for that listing and the seller funnel counts the view
