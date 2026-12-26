@ai @tracking
Feature: A buyer's vote on an assistant answer reaches eval
  The request id that ai gives to a reply is the id that the browser sends with the vote.
  ai runs in mock mode with ASSISTANT_BACKEND=mock; needs ai-assistant-grounding and
  analytics-experiment-reports deployed on the stack (change buyer-ai-surfaces-ui).

  @needsBuyer
  Scenario: The vote of the browser is accepted by eval
    Given a buyer is logged in
    And the browser records assistant replies
    When the buyer opens the assistant page and asks "tai nghe dưới 500k"
    And the buyer clicks thumbs up under the latest assistant reply
    Then the feedback call for the latest reply request id was answered as a success
    And the gateway refuses that buyer the eval review queue with "permission_denied"
