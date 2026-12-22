@engagement @order
Feature: Disputes lose the erased user's id and the free text the user wrote
  A UserErased event on identity.events replaces the user's id in disputes with the anonymous value
  and blanks the claimant's reason and evidence; the dispute row, its status and ruling stay and an
  open dispute stays resolvable. The event is produced to the real topic; every observation is
  through GetDispute as admin and engagement.events.
  (change engagement-side-integrity)

  Scenario: A claimant's dispute is anonymised and its free text blanked
    Given a dispute seller and buyer exist
    And the buyer filed return-linked dispute "d1" with reason "Hàng giả" and 2 evidence URLs
    And the admin resolved dispute "d1" with ruling "BUYER_FAVOUR"
    When a UserErased event for the dispute buyer is consumed by engagement
    Then dispute "d1" has claimant "erased", an empty reason and no evidence URLs
    And dispute "d1" still reads status "RESOLVED" with ruling "BUYER_FAVOUR" and the seller as defendant

  Scenario: An open dispute of the erased user is kept open
    Given a dispute seller and buyer exist
    And the buyer filed dispute "d1" on a plain order and the admin moved it to "INVESTIGATING"
    When a UserErased event for the dispute buyer is consumed by engagement
    Then dispute "d1" has claimant "erased", an empty reason and no evidence URLs
    And dispute "d1" still reads status "INVESTIGATING" with ruling "UNSPECIFIED" and the seller as defendant
    When the admin resolves dispute "d1" after the erasure
    Then dispute "d1" has exactly 1 DisputeResolved facts
