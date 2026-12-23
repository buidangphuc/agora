@buyer @needs_next_dev
Feature: UI core components - state contract and accessibility
  The dev-only /dev/ui catalogue renders every core component in every state.
  These scenarios drive it to prove the shared state contract and a11y rules.
  They need only the frontend (run against `next dev`), no backend services.

  Scenario: A loading button keeps its width and blocks clicks
    Given the UI catalogue is open
    Then the loading button has the same width as the idle button
    And the loading button is busy and shows a spinner
    And activating the loading button does not trigger its click handler

  Scenario: A loading statistic does not shift layout
    Given the UI catalogue is open
    When the statistics switch from loading to their values
    Then the height of every statistic card is unchanged
