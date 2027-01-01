@admin @order
Feature: Staff find the refunds and returns that need somebody
  (change feedback-in-apps)

  Scenario: Undo work: Staff find a return that waits
    Given a member with return.view and return.decide who is signed in to the admin app
    And a buyer with a delivered order
    When the buyer asks for a return of the order
    And the member opens the work page
    Then the return is among the claims that wait
    When the member approves it there
    Then it is no longer among the claims that wait
    And the audit names the member and not the timer for the return
    And the buyer reads "Đã duyệt" on the order
