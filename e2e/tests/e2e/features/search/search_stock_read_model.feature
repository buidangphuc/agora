@search @buyer
Feature: Search read-model stock
  As a buyer
  I want search to show each listing's current stock and let me restrict a search to listings in stock
  So that I do not chase a sold-out listing

  Scenario: A checkout lowers the stock shown in search
    Given a published listing with stock 10 that appears in search
    When a buyer checks out quantity 2 of it through the gateway
    Then within 30 seconds search returns that listing with stock 8
    And within 30 seconds GetListingStock for the searched listing returns stock 8
    When the buyer cancels the order through the gateway
    Then within 30 seconds search returns that listing with stock 10
    When a buyer checks out quantity 10 of it through the gateway
    Then within 30 seconds an in-stock search for that query no longer returns or counts it while the same search without the filter returns it with stock 0
