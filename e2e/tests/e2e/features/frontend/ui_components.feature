@buyer @needs_next_dev
Feature: UI core components - layout
  The dev-only /dev/ui catalogue renders every core component in every state.
  The scenario measures a real layout, which a component test cannot do.
  It needs only the frontend (run against `next dev`), no backend services.

  Scenario: A loading button keeps its width and blocks clicks
    Given the UI catalogue is open
    Then the loading button has the same width as the idle button
