@admin @auth
Feature: Moderation team
  A group of staff with the six moderation permissions works the listing queue, the reports and the
  reviews, and another team cannot (change moderation-rights). Every account, group, listing and
  report is made by the scenario.

  Scenario: Moderation team: Works a report
    Given a seller with a flagged listing and a listing that a buyer has reported
    And a moderation team member created through the gateway
    When the moderation member approves the flagged listing in the queue
    And the moderation member bans the reported listing from the report page
    And the moderation member closes the report on the report page
    Then the flagged listing is on sale for visitors
    And the reported listing is gone for visitors
    And the report is closed
    And audit names the moderation member for each of the three decisions

  Scenario: Moderation team: Another team is refused
    Given a voucher team member created through the gateway for the moderation check
    Then the moderation pages say "Không có quyền" to the voucher member
    And the voucher member's ListModerationQueue, ListReports and HideReview calls answer HTTP 403
