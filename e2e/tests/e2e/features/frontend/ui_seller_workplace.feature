@seller
Feature: Seller Workplace - KPIs, quick actions, pagination and links
  OpenSpec change ui-phase-seller, /seller. Sellers, listings and orders are seeded through
  the gateway; the browser is logged in as the seller.

  Scenario: KPI row reflects the seller's data
    Given a d2 seller has 3 published listings, one with stock 2
    When the d2 seller opens the workplace
    Then the KPI row shows total 3, published 3 and low stock 1 derived from the listings
    When the d2 seller activates the title link of the first product row
    Then the browser opens the public listing page of that product
