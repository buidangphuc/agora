@recommendations @ai
Feature: The home feed answers a buyer with fresh activity (add-recsys-nearline-signals)
  A product page view reaches the recsys nearline consumer through the tracking endpoint, and ai reads the
  nearline signals when it ranks. How a signal changes the order is proven by the ai unit tests.

  Scenario: Home feed answers a buyer who just viewed a listing
    Given a buyer is logged in
    And a seller has posted listings
    When the buyer opens one of those listings
    And the buyer asks for home-feed recommendations through the gateway
    Then the gateway answers with recommendations, or reports unavailable while no model is trained
