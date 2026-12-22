@promo
Feature: Admin promotions are audited and fail closed
  A platform voucher, and a flash sale or ad campaign created by an admin, each leave one
  team-audit event written before the change. When the audit trail cannot be written the
  admin call is refused and nothing is created. A seller's own promotions are not audited and
  do not depend on team-audit.

  Scenario: Promotion audit: Admin creates a platform voucher
    Given the seeded admin for the promotion audit check
    When the admin creates a PLATFORM voucher with a fresh code, discount type percent and value 10
    Then the promotion call succeeds
    And the voucher exists
    And the audit log holds exactly one "voucher.platform_create" event for the voucher by the admin with discount type "DISCOUNT_TYPE_PERCENT" and value "10"

  @destructive
  Scenario: Promotion audit: Audit down blocks a platform voucher
    Given the seeded admin for the promotion audit check
    And team-audit is stopped for the promotion audit check
    When the admin creates a PLATFORM voucher with a fresh code, discount type percent and value 10
    Then the promotion call fails with code "unavailable"
    And the voucher is not found
