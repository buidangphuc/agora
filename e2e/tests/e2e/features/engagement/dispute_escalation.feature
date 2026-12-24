@engagement @order
Feature: A buyer escalates a rejected return to a dispute and an admin rules on it
  CreateDispute accepts a return_id that order reports as escalatable and only an admin may call
  ResolveDispute; each change leaves an audit event. Everything runs through the gateway with real
  users; the return timers come from compose/standing.yaml
  (auto-complete 12s, return window 20s). (engagement-dispute-escalation, initiative q6-trust-enforcement)

  Scenario: Dispute escalation: A buyer cannot rule on their own dispute end to end
    Given a seller and a buyer exist
    And the buyer has order "o1" with a "rejected" return "r1"
    When the buyer escalates return "r1" of order "o1" as dispute "d1"
    Then the dispute call succeeds with dispute "d1" OPEN and linked to return "r1"
    When the buyer moves dispute "d1" to "RESOLVED" with ruling "BUYER_FAVOUR"
    Then the dispute call is refused with code "permission_denied"
    And dispute "d1" reads status "OPEN" with ruling "UNSPECIFIED"
    And dispute "d1" has 0 dispute.resolve audit events
    When the admin moves dispute "d1" to "INVESTIGATING"
    Then the dispute call succeeds
    And dispute "d1" has 1 dispute.resolve audit events
