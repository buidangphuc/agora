@engagement @order
Feature: A stale investigating update never reopens a resolved dispute
  UpdateDispute is a compare-and-set on the status the service read, so an admin who read
  INVESTIGATING cannot overwrite a dispute another admin just resolved. Everything runs through
  the gateway with real users; DisputeResolved is read off engagement.events.
  (change engagement-side-integrity)

  Scenario: Dispute escalation: A stale investigating update does not reopen a resolved dispute
    Given a dispute seller and buyer exist
    And the buyer filed dispute "d1" on a plain order and the admin moved it to "INVESTIGATING"
    When the admin resolves dispute "d1" with ruling "BUYER_FAVOUR" while 8 stale INVESTIGATING note updates are sent
    Then dispute "d1" is read as "RESOLVED" with a resolution that is not the stale note
    And dispute "d1" has exactly 1 DisputeResolved facts
    And a later INVESTIGATING note update of dispute "d1" is refused with code "failed_precondition"
    And dispute "d1" is read as "RESOLVED" with a resolution that is not the stale note
