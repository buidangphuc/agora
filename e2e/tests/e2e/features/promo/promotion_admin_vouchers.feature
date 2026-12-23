@promo
Feature: Admin stops and edits platform vouchers, with clear errors (promotion-admin-vouchers)
  An admin stops a platform voucher or moves its end date and raises its quota through the
  gateway, every admin voucher write is audited first and fails closed, a taken code is
  ALREADY_EXISTS, and audit-down differs from promotion-down. Scenario names echo the spec
  scenarios of openspec/changes/promotion-admin-vouchers. Every refusal is paired with a
  positive control (the same admin can still stop the voucher, or the reservation was valid
  before) so it cannot pass vacuously.

  Scenario: V1a next reservation is refused
    Given the seeded admin for the voucher admin checks
    And a registered buyer for the voucher admin checks
    And an active platform voucher with quota 5 and 0 used
    And a control reservation of the voucher is accepted
    And the admin has stopped the voucher
    When the buyer previews the voucher through the gateway
    Then the last reservation is refused with reason "inactive"

  @needs_git
  Scenario: V34 gaps removed
    Given the gaps document of the change
    Then the gaps document has no row whose id is G9, G10 or G11

  @needs_git
  Scenario: V35 other gaps untouched
    Given the gaps document of the change
    Then rows G9, G10 and G11 are removed from the base and no row is added
    And every other row is byte-identical and every row has the table format of the header
