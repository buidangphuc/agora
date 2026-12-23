@shop @needsSeller
Feature: Shop page featured listings and theme
  The public shop page (change shop-page-featured-theme) shows the storefront's featured listings
  above the grid and applies its theme to the hero header. Everything is seeded through the real
  gateway API and read back in the browser.

  Scenario: Featured listings appear first in the chosen order
    Given the seller owns 4 published listings
    And the seller features the listings in the order "B,A,C"
    When a visitor opens the shop page once the shop grid lists listing "D"
    Then the featured block shows the listings "B,A,C" in that order
    And the main grid contains none of the listings "A,B,C"
