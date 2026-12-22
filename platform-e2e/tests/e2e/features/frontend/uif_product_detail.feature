@buyer @destructive
Feature: Product detail failure paths with a real service outage (ui-phase-product-detail)
  Each scenario genuinely stops or pauses an agora container (team-ai for the AI summary and the
  recommendations, team-domain for the listing read) and restores it in teardown. Destructive:
  serial lane only.

  Scenario: The summary does not block the page
    Given a listing with reviews exists for the failure paths
    When team-ai is paused so that its callers hang
    And a guest opens the listing page without waiting for its streamed sections
    Then the listing header, price and actions are visible while the AI summary shows a skeleton
    And the listing header, price and actions are visible while the recommendations show one skeleton row
    When team-ai is running again and answers through the gateway
    And the guest reloads the listing page
    Then the AI review summary card is shown in place of the skeleton
