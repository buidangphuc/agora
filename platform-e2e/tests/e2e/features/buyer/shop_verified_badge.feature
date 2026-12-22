@buyer @seller_kyc_ui
Feature: KYC lives only in the seller app and the shop page shows a public verified badge
  The buyer app serves no /account/verification and links nowhere to it. /shop/[id] shows a
  "Đã xác minh" badge if and only if the seller is VERIFIED and exposes no other verification state.
  Sellers become VERIFIED only through the real KYC RPCs; the lookup failure stops team-verification.
  (seller-kyc-ui)

  @needsSeller
  Scenario: Verified seller's shop shows the badge
    Given the seller was approved by an admin through ReviewKyc
    When an anonymous visitor opens the shop page of the seller
    Then the shop page contains exactly 1 "Đã xác minh" badge
