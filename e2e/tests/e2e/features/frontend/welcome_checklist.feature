@buyer
Feature: Welcome banner, activation checklist and own vouchers (frontend-welcome-checklist)
  A newly registered buyer sees the NEW_USER voucher in a banner and a three-step checklist on / and
  /account/* for 14 days, finds the voucher on /vouchers and in the checkout picker, and can dismiss
  each part. Account age is shifted by updating created_at of the buyer's own identity row; the
  voucher is read back through VoucherService.ListMyVouchers, the same read the pages render.
  Scenarios that need a failing or stalled upstream read, a buyer with no NEW_USER voucher, or an
  expired voucher are verified by the Vitest tests named in apps/buyer/FEATURES.yaml.

  Scenario: W6 Own voucher offered and applied
    Given a welcome buyer holding a NEW_USER voucher is signed in with a qualifying cart and an address
    When the welcome buyer opens the payment step
    And the welcome buyer picks the voucher from the picker
    Then the voucher code is marked applied in the platform slot
    And the checkout quote carries the voucher code as the platform voucher
    And the discount row shows a discount
