@admin @auth
Feature: Insight and referral teams
  A group of staff with insight.view reads the cockpit, a group with the referral permissions works on
  the held rewards, and neither opens the work of the other (change admin-scope-removal). Every
  account and group is made by the scenario.

  Scenario: Remaining teams: The insight team reads the cockpit
    Given an insight team member with "insight.view"
    When the insight member opens the admin app
    Then the cockpit is shown with its reports
    And the insight member reads "Không có quyền" on "/admin/audit"
    And the insight member reads "Không có quyền" on "/admin/referrals"
    And the insight member's QueryAuditLog and ListHeldRewards calls answer HTTP 403

  Scenario: Remaining teams: The referral team opens its page from an old link
    Given a referral team member with "referral.view referral.decide"
    When the referral member opens "/admin/cases" in the admin app
    Then the browser is on the referral rewards page with its list
    And the referral member reads "Không có quyền" on "/admin/cockpit"
