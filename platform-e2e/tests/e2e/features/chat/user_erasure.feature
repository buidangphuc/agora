@chat
Feature: team-chat replaces an erased user's messages on UserErased
  A UserErased event on identity.events replaces the text of every message the user sent with a
  placeholder, empties rich payloads, keeps the thread and the counterparty's messages and fixes the
  thread preview. The event is produced to the real topic; the counterparty reads the result through
  GetThreadMessages and ListThreads.
  (change content-user-erasure)

  Scenario: The user's messages are replaced and the thread is kept
    Given a seller "S" with a listing "L"
    And a buyer "U" who sent 3 messages in a thread with "S" on "L" where "S" sent 2
    And a buyer "B" who sent 3 messages in a thread with "S" on "L" where "S" sent 2
    And the thread of "B" is recorded
    When a UserErased event for "U" is consumed
    Then the 3 messages of "U" read "Tin nhắn đã bị xóa" with sender name "Người dùng đã xóa", the 2 messages of "S" are unchanged and the thread still lists for "S"
    And the messages and thread of "B" are unchanged
