@search
Feature: Search listing stock lookup
  As a service such as team-ai
  I want to read the live projected stock of up to 10 listings by id
  So that I can drop sold-out candidates without running a search

  @destructive
  Scenario: The gateway does not expose the lookup
    When a client sends an HTTP request to the gateway for any path derived from SearchService/GetListingStock
    Then the gateway answers HTTP 404 or 501 for every path
    And team-search records no GetListingStock call
