@chat
Feature: A chat thread's seller is the owner of its listing
  GetOrCreateThread requires a listing id, asks team-domain for the listing and accepts only the
  listing's seller as the seller side of the thread. SendMessage refuses content over 4000
  characters. Everything runs through the gateway with real users.
  (change engagement-side-integrity)

  Scenario: Another user cannot be named as seller
    Given a seller "S" with a listing "L"
    And a buyer "B"
    And a buyer "X"
    When "B" opens a thread naming "X" as seller on "L"
    Then the chat call is refused with code "invalid_argument"
    And "X" lists no thread
    And "B" lists no thread
