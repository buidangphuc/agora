@admin
Feature: Admin listing moderation queue in the browser (frontend-listing-moderation)
  /admin/listings lists flagged listings and the admin approves one. Scenario names echo the spec
  scenarios of openspec/changes/archive/2026-10-18-frontend-listing-moderation. The flagged listing is
  paired with a clean one so the queue check cannot pass vacuously.

  Scenario: Moderation UI: Admin approves a flagged listing end to end
    Given a moderation seller who published a clean and a flagged listing
    And an admin is signed in the browser
    When the visitor opens the moderation queue
    Then the queue lists the flagged listing with a screen flag
    And the queue does not list the clean listing
    When the admin presses "Duyệt" on the flagged listing
    Then the toast "Đã duyệt tin đăng." is shown
    And the flagged listing row leaves the queue
    And an anonymous visitor can open the flagged listing page
