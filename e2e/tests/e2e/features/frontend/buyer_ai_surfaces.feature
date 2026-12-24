@ai @tracking
Feature: A buyer's vote on an assistant answer reaches eval
  The request id that ai gives to a reply is the id under which eval stores the vote from the browser.
  ai runs in mock mode with ASSISTANT_BACKEND=mock; needs ai-assistant-grounding and
  analytics-experiment-reports deployed on the stack (change buyer-ai-surfaces-ui).

  @needsBuyer
  Scenario: The vote reaches eval and is stored as a covert label
    Given a buyer is logged in
    And the browser records assistant replies
    When the buyer opens the assistant page and asks "tai nghe dưới 500k"
    And the buyer clicks thumbs up under the latest assistant reply
    Then the feedback call for the latest reply request id was answered with status 200 and stored true
    And a covert label exists for the latest reply request id
    And the gateway refuses that buyer the eval review queue with "permission_denied"
