@promo
Feature: ValidateAndReserve reports the voucher scope and its shop
  VoucherService.ValidateAndReserve of team-promotion echoes the stored scope and seller_id of the
  voucher it was asked about (change promotion-voucher-scope, initiative q11-checkout-coherence), so
  the order service can route a code to a shop group or to the platform slot. The call is
  service-only (promotion.reserve) apart from a buyer's own preview namespace.

  Scenario: A buyer preview receives the scope
    Given a registered voucher buyer
    And a platform voucher with minimum spend 0
    When the buyer reserves the platform voucher under their own preview namespace
    Then the reserve is valid with scope "VOUCHER_SCOPE_PLATFORM" and no seller
    And no hold exists for the buyer's preview reservation
