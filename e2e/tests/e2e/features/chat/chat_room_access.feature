@chat
Feature: Only the two participants of a chat thread open its live room
  The gateway asks chat whether the caller takes part in the thread before it opens the room
  `chat:<thread id>` of /api/events/live. A signed-in stranger is refused.
  (change chat-room-access)

  Scenario: A stranger cannot open the live room of a thread
    Given a seller "S" with a listing "L"
    And a buyer "B"
    And a buyer "X"
    When "B" opens a thread naming "S" as seller on "L"
    Then "B" gets the connected event of the thread's live room
    And "S" gets the connected event of the thread's live room
    And "X" is refused the thread's live room with status 403
