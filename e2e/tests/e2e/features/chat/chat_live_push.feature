@chat
Feature: A new chat message reaches an open conversation at once
  The gateway reads chat.events and tells the live room of the thread, and the buyer app reads the
  newest page on that hint. The fallback poll runs every 30 seconds while the stream is open.
  (change chat-live-push)

  Scenario: A seller's message appears in the open conversation of the buyer
    Given a seller "S" with a listing "L"
    And a buyer "B"
    When "B" opens a thread naming "S" as seller on "L"
    And "B" has the conversation open in the buyer app with its live stream connected
    And "S" sends a message in the thread
    Then the message shows in the open conversation within 10 seconds
