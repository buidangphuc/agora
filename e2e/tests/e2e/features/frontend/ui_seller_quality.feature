@seller
Feature: Seller pages - layout shift
  OpenSpec change ui-phase-seller. Layout shift comes from the browser's layout-shift entries.

  Scenario: Skeleton matches the page footprint
    Given a d2 seller has 3 published listings
    When the d2 seller opens the workplace from the wallet page while the data is slow
    Then a skeleton with the KPI row and table rows shows first and the page then replaces it without a layout shift
