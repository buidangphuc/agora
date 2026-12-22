@buyer
Feature: Welcome banner, activation checklist and own vouchers (frontend-welcome-checklist)
  A newly registered buyer sees the NEW_USER voucher in a banner and a three-step checklist on / and
  /account/* for 14 days, finds the voucher on /vouchers and in the checkout picker, and can dismiss
  each part. Account age is shifted by updating created_at of the buyer's own identity row; the
  voucher is read back through VoucherService.ListMyVouchers, the same read the pages render.
  Scenarios that need a failing or stalled upstream read, a buyer with no NEW_USER voucher, or an
  expired voucher are verified by the Vitest tests named in team-frontend/FEATURES.yaml.

  Scenario: W1 Own vouchers listed above the platform list
    Given a welcome buyer holding a NEW_USER voucher is signed in
    And the platform voucher "SAVE10" exists
    And the welcome buyer's account is 2 days old
    When the welcome buyer opens the home page
    Then the welcome banner shows the voucher code, the amount in đ and the expiry date
    When the welcome buyer opens the vouchers page
    Then the page has a "Voucher của bạn" section containing the voucher code, its amount and its expiry
    And the section comes before the platform voucher "SAVE10"

  Scenario: W6 Own voucher offered and applied
    Given a welcome buyer holding a NEW_USER voucher is signed in with a qualifying cart and an address
    When the welcome buyer opens the payment step
    And the welcome buyer picks the voucher from the picker
    Then the voucher code is marked applied in the platform slot
    And the checkout quote carries the voucher code as the platform voucher
    And the discount row shows a discount

  Scenario: W10 Voucher not yet issued
    Given a freshly registered welcome buyer is signed in
    When the welcome buyer opens the addresses page
    Then the welcome banner shows the pending text without a code until the voucher exists
    And within 10 seconds the welcome banner shows the voucher code

  Scenario: W16 Steps ticked from the reads
    Given a welcome buyer without address or order is signed in
    And the welcome buyer follows a shop
    When the welcome buyer opens the home page
    Then the checklist step "Theo dõi một shop" is done
    And the checklist step "Thêm địa chỉ giao hàng" is not done
    And the checklist step "Đặt đơn đầu tiên" is not done
