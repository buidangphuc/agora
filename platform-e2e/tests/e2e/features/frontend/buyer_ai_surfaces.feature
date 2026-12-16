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
  Scenario: The stream route is gone
    Given a buyer is logged in
    When a client posts to "/api/assistant/stream"
    Then the response status is 404

  @needsBuyer
  Scenario: Card impressions carry the placement and the request id
    Given a buyer is logged in
    And the browser records AI beacons
    And the browser records assistant replies
    When the buyer opens the assistant page and asks "tai nghe dưới 500k"
    Then every assistant card has an impression beacon with placement "assistant.suggestions"
    And every assistant impression carries an impressionId equal to the reply request id and a non-empty modelVersion
    And the assistant impression positions are 1 up to the number of cards


  Scenario: The home entry points to the assistant page
    When a visitor opens the home page
    Then the assistant entry is a link to "/assistant"
    When the visitor activates the assistant entry
    Then the visitor lands on the assistant page


  @needsBuyer
  Scenario: A consenting buyer rates an assistant reply
    Given a buyer is logged in
    And the browser records assistant replies
    When the buyer opens the assistant page and asks "tai nghe dưới 500k"
    Then the latest assistant reply shows exactly 1 thumbs up button and 1 thumbs down button, both enabled and none pressed
    When the buyer clicks thumbs up under the latest assistant reply
    Then the thumbs up button is pressed
    And the feedback call for the latest reply request id was answered with status 200 and stored true
    And a covert label exists for the latest reply request id

  @needsBuyer
  Scenario: A consenting signed-in buyer sees the buttons
    Given a buyer is logged in
    And the browser records assistant replies
    When the buyer opens the assistant page and asks "tai nghe dưới 500k"
    Then the latest assistant reply shows exactly 1 thumbs up button and 1 thumbs down button, both enabled and none pressed

  @needsBuyer
  Scenario: Thumbs up sends the reply id and helpful true
    Given a buyer is logged in
    And the browser records assistant replies
    When the buyer opens the assistant page and asks "tai nghe dưới 500k"
    And the buyer clicks thumbs up under the latest assistant reply
    Then the thumbs up button is pressed
    And the feedback call for the latest reply request id was answered with status 200 and stored true

  @needsBuyer
  Scenario: Without analytics consent nothing is rendered or sent
    Given a buyer is logged in
    And the buyer has withdrawn analytics consent
    And the browser records assistant replies
    When the buyer opens the assistant page and asks "tai nghe dưới 500k"
    Then the latest assistant reply shows 0 thumbs buttons
    And no feedback call was made

  @needsBuyer
  Scenario: The vote reaches team-eval and is stored as a covert label
    Given a buyer is logged in
    And the browser records assistant replies
    When the buyer opens the assistant page and asks "tai nghe dưới 500k"
    And the buyer clicks thumbs up under the latest assistant reply
    Then the feedback call for the latest reply request id was answered with status 200 and stored true
    And a covert label exists for the latest reply request id

  @needsBuyer
  Scenario: The feedback id equals the beacon impression id
    Given a buyer is logged in
    And the browser records AI beacons
    And the browser records assistant replies
    When the buyer opens the assistant page and asks "tai nghe dưới 500k"
    And the buyer clicks thumbs down under the latest assistant reply
    Then the feedback call carries request id equal to the impressionId of the reply beacons and helpful false

  @needsBuyer
  Scenario: A buyer without analytics consent sees no thumbs
    Given a buyer is logged in
    And the buyer has withdrawn analytics consent
    And the browser records assistant replies
    When the buyer opens the assistant page and asks "tai nghe dưới 500k"
    Then the latest assistant reply shows 0 thumbs buttons
    And no feedback call was made

  @needsBuyer
  Scenario: A failed vote is silent
    Given a buyer is logged in
    And the browser records assistant replies
    And team-eval is stopped
    When the buyer opens the assistant page and asks "tai nghe dưới 500k"
    And the buyer clicks thumbs up under the latest assistant reply
    Then the assistant page shows no alert and no new text
    And the thumbs up button is not pressed

  @needsBuyer
  Scenario: An early vote is kept
    Given a buyer is logged in
    And the browser records assistant replies
    When the buyer opens the assistant page and asks "tai nghe dưới 500k"
    And the buyer clicks thumbs up under the latest assistant reply before team-eval has snapshotted it
    Then the thumbs up button is pressed
    And the feedback call for the latest reply request id was answered with status 200 and stored true
    When team-eval snapshots the latest reply
    Then within 30 seconds a buyer_thumb PASS label exists for the latest reply request id
