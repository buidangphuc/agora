@recommendations @ai
Feature: The home feed answers through its ranking placement (recsys-gbdt-trainer)
  The home feed is a GBDT placement: ai ranks it with the artifact the recsys job publishes, and with fixed
  weights while there is none. The order an artifact produces is proven by the ai unit tests, because no API
  call publishes an artifact.

  Scenario: Home feed answers a buyer who added a listing to the cart
    Given a buyer is logged in
    And a seller has posted listings
    When the buyer adds one of those listings to the cart
    And the buyer asks for home-feed recommendations through the gateway
    Then the gateway answers with recommendations, or reports unavailable while no model is trained
