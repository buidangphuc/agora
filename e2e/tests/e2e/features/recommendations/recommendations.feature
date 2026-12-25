@recommendations @buyer
Feature: "Gợi ý cho bạn" recommendations row (surface-recommendations)
  As a logged-in buyer, a "Gợi ý cho bạn" recommendations row is shown on the
  home page (context HOMEPAGE). It is populated from ai
  (RecommendationService/Recommend) through the gateway using the caller's
  session, never by a direct browser call to ai. When the service is
  unavailable (no trained model yet) the page still renders and the row is hidden.

  # The people and the listings come from the API and nothing is written to a store. The scenarios
  # hold with and without a trained model, and never look at which listings are recommended.

  @needsBuyer
  Scenario: Logged-in buyer sees a recommendations row sourced from ai
    Given a buyer is logged in
    And a seller has posted listings
    When I navigate to the "home" page
    Then the recommendations row shows cards, or the page has no row when there is nothing to show
    And the browser markup carries no ai address or recommendation service client
    And a recommended card opens its listing page
