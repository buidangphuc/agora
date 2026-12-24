@admin
Feature: Admin cases inbox in the browser (frontend-listing-moderation)
  /admin/cases lists reports; the admin bans the listing and closes the report. Scenario names echo
  the spec scenarios of openspec/changes/archive/2026-10-18-frontend-listing-moderation.

  Scenario: Moderation UI: Admin bans a reported listing and closes the report
    Given a moderation seller with a published clean listing
    And a freshly registered moderation buyer
    And the engagement service knows the moderation listing
    And the buyer has reported the listing through the gateway with the note "Hàng nhái"
    And an admin is signed in the browser
    When the admin opens the cases inbox
    And the admin starts "Xử lý tin đăng" on the report with decision "Khóa" and reason "Hàng giả"
    And the admin closes the report as "Đã xử lý" with the note "Đã khóa tin đăng"
    Then the toast "Đã đóng báo cáo." is shown
    And an anonymous reader gets not_found for the reported listing
    And the report is listed under "Đã xử lý" and no longer under "Đang mở"
