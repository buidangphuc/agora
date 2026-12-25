@buyer
Feature: Marking notifications as read
  As a buyer, I can clear my unread notifications one by one or all at once,
  without touching the notifications of anyone else.

  Scenario: A buyer clears unread notifications without touching another user
    Given two buyers who each hold two unread price-drop notifications
    When the first buyer opens one of the unread notifications
    Then the browser shows the listing of that notification
    When the first buyer goes back to the notifications center
    Then the notifications center shows 1 unread notification
    When the first buyer marks all notifications as read
    Then the notifications center shows no unread notification
    And the unread count of the first buyer is 0
    And the first buyer is refused when marking a notification of the second buyer as read
    And the unread count of the second buyer is still 2
