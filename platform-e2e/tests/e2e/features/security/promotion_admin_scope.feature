@promo
Feature: Promotion admin operations need the promotion.admin scope
  team-identity issues promotion.admin to the admin role only. The gateway gates the five promotion
  admin procedures on promotion.admin; team-promotion requires admin and promotion.admin on its
  admin-only RPCs and takes the admin branch of mixed RPCs only with promotion.admin. Tokens without
  it are signed with the local dev identity key. Change: promotion-admin-scope (auth,
  edge-route-policy, promotion-access-control). Needs the rebuilt team-identity, team-promotion and
  team-gateway images.

  Scenario: Promotion admin scope: the admin deactivates a platform voucher
    Given the seeded admin for the promotion-scope checks
    And the seeded admin has created a platform voucher
    When the seeded admin calls ListCampaigns
    Then the promotion call succeeds with a campaigns list
    When the seeded admin calls DeactivateVoucher on that voucher
    Then the promotion call succeeds
    And that voucher is inactive
