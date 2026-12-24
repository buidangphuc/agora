@admin @engagement @order
Feature: The admin Khiếu nại tab in the browser (frontend-dispute-cases)
  An admin investigates an escalated return and rules from /admin/cases?tab=disputes. Orders, returns
  and disputes are seeded through the gateway by real, distinct users; every outcome is read off the
  rendered page.

  Scenario: Admin investigates and rules for the buyer in the browser
    Given an OPEN dispute on that rejected return
    And the dispute admin is signed in the browser
    When the admin opens the dispute detail by deep link
    Then the dispute detail shows "Đang chờ xử lý"
    When the admin clicks "Bắt đầu điều tra" on the dispute detail
    Then the browser is on the dispute detail at "tab=disputes&dispute=<id>"
    And the dispute detail shows "Đang điều tra"
    And the dispute detail offers "Giải quyết"
    When the admin picks the ruling "Người mua thắng"
    And the admin clicks "Giải quyết" on the dispute detail
    Then the dispute detail shows the buyer-favour confirmation
    When the admin clicks "Xác nhận" on the dispute detail
    Then the dispute detail shows "Đã giải quyết"
    When the dispute buyer is signed in the browser
    And the buyer reloads the order after the refund settles
    Then the returns tab shows the return as "Đã hoàn tiền"
    And the order detail dispute shows the ruling "Người mua thắng"
