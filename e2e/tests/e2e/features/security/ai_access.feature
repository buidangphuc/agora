@ai @auth
Feature: AI tools and recommendations are authorized per caller
  As the platform
  I want AI seller tools to need seller rights and recommendations to be bound to the caller
  So that a buyer cannot use seller tools and nobody reads another user's personalised feed

  @recommendations
  Scenario: A buyer cannot fetch another user's recommendations
    Given two registered buyers
    When buyer A calls Recommend through the gateway naming buyer B's user_id
    Then the answer is the one buyer A gets without naming anyone
