@ai @tracking
Feature: Buyer AI surfaces show the grounded unary assistant answer and report provenance
  The assistant page sends one ShoppingAssistant call per question, no stream route exists, cards report
  impressions with the placement and the reply request id, and the home entry opens the assistant page.
  team-ai runs in mock mode with ASSISTANT_BACKEND=mock; needs ai-assistant-grounding and
  analytics-experiment-reports deployed on the stack (change buyer-ai-surfaces-ui).

  @needsBuyer
  Scenario: One call per question and no stream
    Given a buyer is logged in
    And the browser records assistant replies
    When the buyer opens the assistant page and asks "tai nghe dưới 500k"
    Then the assistant page made exactly 1 assistant action request and 0 stream requests
    And the assistant bubble text equals the reply text of that response

  @needsBuyer
  Scenario: The vote reaches team-eval and is stored as a covert label
    Given a buyer is logged in
    And the browser records assistant replies
    When the buyer opens the assistant page and asks "tai nghe dưới 500k"
    Then the latest assistant reply shows exactly 1 thumbs up button and 1 thumbs down button, both enabled and none pressed
    When the buyer clicks thumbs up under the latest assistant reply
    Then the thumbs up button is pressed
    And the feedback call for the latest reply request id was answered with status 200 and stored true
    And a covert label exists for the latest reply request id
