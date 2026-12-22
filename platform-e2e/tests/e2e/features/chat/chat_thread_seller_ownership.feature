@chat
Feature: A chat thread's seller is the owner of its listing
  GetOrCreateThread requires a listing id, asks team-domain for the listing and accepts only the
  listing's seller as the seller side of the thread. SendMessage refuses content over 4000
  characters. Everything runs through the gateway with real users.
  (change engagement-side-integrity)

  Scenario: The owner of the listing is accepted as seller
    Given a seller "S" with a listing "L"
    And a buyer "B"
    When "B" opens a thread with "S" on "L"
    Then the thread is created with seller "S" and listing "L"
    And "B" and "S" both list the thread

  Scenario: Another user cannot be named as seller
    Given a seller "S" with a listing "L"
    And a buyer "B"
    And a buyer "X"
    When "B" opens a thread naming "X" as seller on "L"
    Then the chat call is refused with code "invalid_argument"
    And "X" lists no thread
    And "B" lists no thread

  Scenario: A thread without a listing is rejected
    Given a seller "S" with a listing "L"
    And a buyer "B"
    When "B" opens a thread with "S" without a listing
    Then the chat call is refused with code "invalid_argument"
    And "B" lists no thread

  Scenario: Content above the cap is refused
    Given a seller "S" with a listing "L"
    And a buyer "B"
    And "B" has a thread with "S" on "L"
    When "B" sends a message of 4001 characters in that thread
    Then the chat call is refused with code "invalid_argument"
    And that thread holds 0 messages
    When "B" sends a message of 4000 characters in that thread
    Then the chat call succeeds
    And that thread holds 1 messages
