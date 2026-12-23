@admin @engagement @order
Feature: Dispute escalation and the admin Khiếu nại tab in the browser (frontend-dispute-cases)
  A buyer escalates a rejected return from the order detail and an admin investigates and rules
  from /admin/cases?tab=disputes. Orders, returns and disputes are seeded through the gateway by
  real, distinct users; every outcome is read off the rendered page and, where the spec promises
  state, off the gateway. Refusals are paired with a positive control.

  Scenario: Buyer escalates a rejected return in the browser
    Given a buyer with a paid online order whose return the seller rejected
    When the buyer opens the returns tab of the order
    Then the return card offers the escalate button
    When the buyer escalates the return with the reason "Người bán từ chối vô lý"
    Then the order detail shows a dispute "Đang chờ xử lý" and no escalate button
    And the gateway lists exactly one OPEN dispute for the order linked to the return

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
