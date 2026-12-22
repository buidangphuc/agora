@engagement @order
Feature: A buyer escalates a rejected return to a dispute and an admin rules on it
  CreateDispute accepts a return_id that team-order reports as escalatable, ResolveDispute enforces
  the state machine and a ruling, the audit event is written first, DisputeResolved reaches
  engagement.events once, and the order and admin lists show the disputes. Everything runs through
  the gateway with real users; the return timers come from compose/order-inventory.override.yaml
  (auto-complete 12s, return window 20s). (engagement-dispute-escalation, initiative q6-trust-enforcement)

  @destructive
  Scenario: Dispute escalation: Audit down blocks the ruling
    Given a seller and a buyer exist
    And the buyer has order "o1" with a "rejected" return "r1"
    When the buyer escalates return "r1" of order "o1" as dispute "d1"
    And the admin moves dispute "d1" to "INVESTIGATING"
    And team-audit is stopped
    And the admin moves dispute "d1" to "RESOLVED" with ruling "BUYER_FAVOUR"
    Then the dispute call is refused with code "unavailable"
    And the dispute call message is "service unavailable"
    And dispute "d1" reads status "INVESTIGATING" with ruling "UNSPECIFIED"
    And dispute "d1" has 0 DisputeResolved facts on engagement.events
    When team-audit is started again
    And the admin moves dispute "d1" to "RESOLVED" with ruling "BUYER_FAVOUR"
    Then the dispute call succeeds
    And dispute "d1" reads status "RESOLVED" with ruling "BUYER_FAVOUR"
    And dispute "d1" has 2 dispute.resolve audit events

  Scenario: Dispute escalation: Rejected return to resolved dispute end to end
    Given a seller and a buyer exist
    And the buyer has order "o1" with a "rejected" return "r1"
    When the buyer escalates return "r1" of order "o1" as dispute "d1"
    And the admin moves dispute "d1" to "INVESTIGATING"
    Then return "r1" still reads REJECTED
    When the admin moves dispute "d1" to "RESOLVED" with ruling "BUYER_FAVOUR"
    Then the dispute call succeeds
    And the buyer reads dispute "d1" as RESOLVED with ruling "BUYER_FAVOUR" and return "r1"
    And dispute "d1" has 2 dispute.resolve audit events whose last carries ruling "buyer_favour" and return "r1"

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
