@order
Feature: Erasing a referrer voids the pending reward and never blocks reward processing
  A UserErased event for a referrer sets the referrer's PENDING reward to VOID in the erasure
  transaction and keeps the ledger rows; a later order of the referee changes nothing and no record
  reaches the referral DLQ. The event is produced to the real topic; VOID rewards are omitted from
  ListReferralRewards, so the voided row is read from referral_db; the rest is observed through
  ListReferralRewards and the broker.
  (change engagement-side-integrity)

  Scenario: An order of an erased referrer's referee creates no reward and no retry
    Given a seller with a stocked listing for referral orders
    And an inviter "I" with a referral code and an invitee "R1" who registered with it and completed a first order
    And the only reward of "I" is PENDING
    When a UserErased event for "I" is consumed
    Then the reward of "I" is VOID with the same id and amount
    When "R1" completes an order
    And the referral order events were consumed
    Then the rewards of "I" are still exactly that one VOID reward
    And no record of the later order of "R1" reached the referral order DLQ
