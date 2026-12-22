@notification
Feature: team-notification deletes an erased user's notification data on UserErased
  A UserErased event on identity.events deletes the user's notifications, alert subscriptions and
  notification preferences and nothing of another user. The event is produced to the real topic;
  everything is read back through ListNotifications, ListAlertSubscriptions and GetNotificationPrefs.
  (change content-user-erasure)

  Scenario: The user's notification data is deleted
    Given a seller "S" with a listing "L"
    And a buyer "U" with notifications, 2 alert subscriptions on "L" and a preferences row
    And a buyer "B" with notifications, 2 alert subscriptions on "L" and a preferences row
    And the notification data of "B" is recorded
    When a UserErased event for "U" is consumed
    Then "U" has no notifications, no alert subscriptions and default preferences
    And the notification data of "B" is unchanged
