@chat
Feature: A long chat conversation shows its newest messages
  chat pages a thread back from its newest message. The buyer app opens the newest page, loads older
  messages on request and keeps them when a new message arrives.
  (change chat-latest-page)

  Scenario: A long conversation shows its newest messages and loads older ones on request
    Given a seller "S" with a listing "L"
    And a buyer "B"
    When "B" opens a thread naming "S" as seller on "L"
    And "B" sends messages 1 to 60 in the thread
    And "B" opens the conversation in the buyer app
    Then the conversation shows message 59
    And the conversation does not show message 10
    When the reader asks for older messages
    Then the conversation shows message 1
    When "S" sends messages 61 to 61 in the thread
    Then the conversation shows message 61
    And the conversation shows message 1
