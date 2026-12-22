@buyer
Feature: UI foundation - design tokens and exception shells
  As a visitor, the storefront resolves its colours from design tokens and shows
  a recoverable 404 page for unknown routes.

  Scenario: Unknown route shows the 404 result
    When the visitor opens the unknown route "/does-not-exist"
    Then the response status is 404
    And a not-found result with a link back to home is shown
