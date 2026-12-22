@promo @seller @buyer
Feature: Voucher saga, plan subscription and sponsored ads are gated by caller rights
  team-promotion trusts the voucher saga RPCs only from a SERVICE principal. A user may
  only preview a voucher under their own namespace, and plan subscription, sponsored
  ads and entitlements are seller rights. Asserted through the gateway.

  Scenario: A preview never counts toward the per-user limit
    Given a commerce seller with a published listing priced 1000000 with stock 10
    And an admin created a 10 percent voucher with a quota of 1 and a limit of 1 per buyer
    And a commerce buyer with a saved address
    When the buyer previews the created voucher 2 times for a 1000000 subtotal
    Then every preview is valid with a discount of 100000
    And no voucher hold exists for the buyer's preview
    When the buyer checks out 1 of the listing with the voucher and pays with the mock payment
    Then the order is paid with the 10 percent voucher discount applied
    And the voucher redemption is committed once

  Scenario: A voucher checkout still completes through the saga
    Given a commerce seller with a published listing priced 1000000 with stock 10
    And an admin created a 10 percent voucher with a quota of 5
    And a commerce buyer with a saved address
    When the buyer checks out 2 of the listing with the voucher and pays with the mock payment
    Then the order is paid with the 10 percent voucher discount applied
    And the voucher redemption is committed once
