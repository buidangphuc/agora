@buyer
Feature: Marketplace shell
  As a visitor, the storefront shell shows me the catalog and navigation.

  @smoke
  Scenario: Home landing renders the catalog
    Given the "home" page is open
    Then the home landing shows the category bar and products
    And the global header shows search and cart
    And the home page settles without layout shift
    When the visitor activates the first category on the home grid
    Then the browser navigates to the search page filtered by that category
