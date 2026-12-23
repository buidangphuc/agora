@recsys @recommendations
Feature: The home page serves what the local stack trained (serve-trained-recs-locally)
  analytics exports its tracking events to Parquet, the recsys job trains on them and ai serves the
  generation by listing id. Training itself is covered by the recsys job scenarios; here a buyer who
  looked at a listing opens the home page, on a stack with or without a trained generation.

  @needsBuyer
  Scenario: Home page opens for a buyer who viewed a listing
    Given a buyer is logged in
    And a seller has posted listings
    When the buyer opens one of those listings
    And I navigate to the "home" page
    Then the recommendations row shows cards, or the page has no row when there is nothing to show
