## MODIFIED Requirements

### Requirement: A buyer disputes a return after order held the money

`EngagementService.CreateDispute` SHALL require a `return_id`. After the scope and every check of the input, it SHALL answer `ALREADY_EXISTS` with reason DISPUTE_OPEN when the caller already has an OPEN or INVESTIGATING dispute of that return. Otherwise it SHALL choose the dispute id and ask `order` to hold the money with exactly one call, `OpenDisputeHold`, which names the return, the order, the dispute and the caller as the buyer, as the service principal `service-engagement` with the scope `order.dispute_hold`. An answer of `order` without a seller or with a limit below 1 SHALL count as no answer. It SHALL store a dispute only after `order` held the money: status `OPEN`, version 1, claimant the caller, and defendant, `award_limit` and `award_fixed` as `order` answered them. The request SHALL have no field for the defendant. At most one dispute per return SHALL be `OPEN` or `INVESTIGATING` at a time. Whether a return can be disputed SHALL be decided by `order` alone; `engagement` SHALL keep no rule about it. The call to `order` SHALL fail closed.

#### Scenario: Dispute escalation: Buyer escalates a rejected return
- **WHEN** the buyer of order "o-1" calls CreateDispute with order_id "o-1", a reason and return_id "r-1", and `order` holds the money and answers the seller, a limit of 429000 and that a part can be awarded
- **THEN** the call returns OK with a dispute in status OPEN and version 1, return_id "r-1", claimant the buyer, defendant that seller, award_limit 429000 and award_fixed false, and `order` received exactly 1 call, whose dispute id is the id of the stored dispute
- **AND** when `order` answers that only the whole can be awarded, the answer and the stored row have award_fixed true
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeEscalatesRejectedReturn`; `contexts/community/engagement/internal/rpc/dispute_hold_pg_test.go` `TestTheFixedAwardOfOrderIsStored`

#### Scenario: Dispute escalation: Return that cannot be escalated is refused
- **WHEN** the buyer calls CreateDispute and `order` refuses the hold with `FAILED_PRECONDITION`
- **THEN** the call returns `FAILED_PRECONDITION` with reason DISPUTE_NOT_ALLOWED and no dispute row exists for that return
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeReturnNotEscalatable`

#### Scenario: Dispute escalation: Second dispute on the same return is refused while one is open
- **WHEN** the buyer calls CreateDispute for return "r-1" while an OPEN or INVESTIGATING dispute of theirs for "r-1" exists, and once when `order` answers that a confirmed hold is open
- **THEN** each call returns `ALREADY_EXISTS` with reason DISPUTE_OPEN, the number of disputes for "r-1" does not change, and `order` receives 0 calls while the dispute is stored
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeDuplicateOpenOnReturn`; `contexts/community/engagement/internal/store/pgtest_dispute_test.go` `TestCreateDisputeRefusedWhileOpenOrInvestigating`

#### Scenario: Dispute escalation: Concurrent creates leave one dispute
- **WHEN** 5 CreateDispute calls for the same return_id run concurrently against the database
- **THEN** exactly 1 call returns OK, the other 4 return `ALREADY_EXISTS`, and 1 dispute row and 1 DisputeChanged row exist for the return
- **VERIFIED BY**: `engagement` `internal/store` `TestCreateDisputeUniqueOpenPerReturnConcurrent`

#### Scenario: Dispute escalation: A closed dispute leaves the decision to order
- **WHEN** the only dispute for return "r-1" is REJECTED and the buyer calls CreateDispute for "r-1", once while `order` holds the money and once while it refuses
- **THEN** the first returns OK with a new OPEN dispute, so that "r-1" has 2 dispute rows, and the second returns `FAILED_PRECONDITION` and stores none
- **VERIFIED BY**: `engagement` `internal/store` `TestCreateDisputeAfterClosedDisputeOnReturn`; `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestOrderAloneDecidesWhetherAReturnIsDisputedAgain`

#### Scenario: Dispute escalation: Unknown return or return of another order
- **WHEN** the buyer calls CreateDispute with a return_id `order` does not know, or one whose order differs from the request's order_id
- **THEN** each call returns `NOT_FOUND` and no dispute is stored
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeReturnNotFoundOrWrongOrder`

#### Scenario: Dispute escalation: Not the buyer of the order
- **WHEN** a user who is not the buyer of order "o-1" calls CreateDispute with order_id "o-1" and a return of it, also while the buyer has an open dispute of that return
- **THEN** `order` is asked with the id of that user as the buyer, each call returns `NOT_FOUND`, no dispute is stored, and the answer does not tell that a dispute exists
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeReturnForeignOrderNoReturnRead`

#### Scenario: Dispute escalation: The seller comes from order
- **WHEN** the buyer calls CreateDispute
- **THEN** the stored defendant is the seller that `order` answered
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeTakesTheSellerFromOrder`

#### Scenario: Dispute escalation: Order unavailable fails closed
- **WHEN** the buyer calls CreateDispute while `order` is down, does not know the call, refuses the service, answers without a seller, with a limit of 0 or a negative one, or does not answer within 2 s
- **THEN** the call returns `UNAVAILABLE` and no dispute is stored
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeReturnUpstreamUnavailable`; `contexts/community/engagement/internal/upstream/dispute_hold_test.go` `TestOpenDisputeHoldFailsClosed`, `TestOpenDisputeHoldIsBoundedWhenOrderHangs`

#### Scenario: Dispute escalation: A dispute needs a return
- **WHEN** the buyer calls CreateDispute for their own order without a return_id
- **THEN** the call returns `INVALID_ARGUMENT`, no dispute is stored and `order` receives 0 calls
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeNeedsAReturn`

#### Scenario: Dispute escalation: Anonymous caller cannot create a dispute
- **WHEN** an anonymous caller calls CreateDispute with a return_id
- **THEN** the call returns `UNAUTHENTICATED` and `order` receives 0 calls
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeReturnAnonymousDenied`

### Requirement: A ruling is audited first and announced once

`ResolveDispute` SHALL write the `audit` event `dispute.resolve` before it changes the dispute, with the existing metadata plus `ruling` (`buyer_favour`, `seller_favour` or empty), `awarded_value` (a decimal number with a ruling for the buyer, else empty) and `return_id`, and SHALL fail closed with `UNAVAILABLE`. The same database transaction that stores a dispute or changes its status SHALL write exactly one `DisputeChanged` to the outbox, with the ids of dispute, order and return, the new and the previous status, the ruling, the awarded value, `whole_award` (true exactly for a ruling for the buyer that awards the stored `award_limit`), the version after the change, `resolver_id` = the user id of the member from the verified Principal (empty for OPEN) and the time that the row shows as its last change. It is relayed to `engagement.events` with key = order id and the event id `dispute-changed:<dispute_id>:<version>`. The envelope SHALL have no principal for any status, so that no record names the buyer. A new note alone SHALL write none. `engagement` SHALL write no other event about a dispute.

#### Scenario: Dispute escalation: Buyer-favour ruling writes the audit event and one fact
- **WHEN** admin "adm-1" resolves INVESTIGATING dispute "d-1" (order "o-1", return "r-1", limit 429000) with status RESOLVED, ruling BUYER_FAVOUR and an award of 200000
- **THEN** exactly one `dispute.resolve` audit event is written before the update with metadata ruling "buyer_favour", awarded_value "200000" and return_id "r-1", and exactly one DisputeChanged row exists with status RESOLVED, previous status INVESTIGATING, ruling BUYER_FAVOUR, awarded value 200000, whole_award false, version 3 and resolver_id "adm-1", and its envelope has no principal
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeBuyerFavourAuditAndEvent`; `contexts/community/engagement/internal/store/facts_pg_test.go` `TestARulingEnqueuesOneDisputeChanged`

#### Scenario: Dispute escalation: The event of a new dispute does not hold its buyer
- **WHEN** a signed-in buyer opens a dispute with a reason and a link
- **THEN** the one outbox row has the envelope type DisputeChanged, the request id and no principal, and no byte of it holds the id of the buyer, the id of the seller, the reason or the link
- **VERIFIED BY**: `contexts/community/engagement/internal/store/facts_pg_test.go` `TestAnOpenedDisputeIsAnnouncedWithoutItsBuyer`

#### Scenario: Dispute escalation: The event tells a part from the whole
- **WHEN** staff award 200000 and 429000 of a limit of 429000, the whole of a limit that is fixed, and rule for the seller
- **THEN** `whole_award` is false, true, true and false
- **VERIFIED BY**: `contexts/community/engagement/internal/store/facts_pg_test.go` `TestTheEventTellsAPartFromTheWhole`

#### Scenario: Dispute escalation: Rejected dispute carries no ruling
- **WHEN** an admin moves an INVESTIGATING dispute to REJECTED with no ruling
- **THEN** one DisputeChanged row is written with status REJECTED, ruling unspecified and awarded value 0
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeRejectedEventNoRuling`

#### Scenario: Dispute escalation: Seller-favour ruling is announced
- **WHEN** an admin resolves an INVESTIGATING return-linked dispute with ruling SELLER_FAVOUR
- **THEN** one DisputeChanged row is written with ruling SELLER_FAVOUR and awarded value 0
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeSellerFavourEvent`

#### Scenario: Dispute escalation: Audit is written before the update
- **WHEN** ResolveDispute runs for an INVESTIGATING dispute
- **THEN** the recorded call order is the audit write, then the status update with its outbox row
- **VERIFIED BY**: `engagement` `internal/engagement` `TestResolveDisputeAuditBeforeUpdateAndEvent`

#### Scenario: Dispute escalation: Audit down blocks the ruling
- **WHEN** `audit` is down or `UPSTREAM_AUDIT_ADDR` is unset during ResolveDispute on an INVESTIGATING dispute
- **THEN** the call returns `UNAVAILABLE`, the status and the version stay and 0 DisputeChanged rows are written
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_audit_test.go` `TestResolveDisputeAuditDownIsUnavailable`; `contexts/community/engagement/internal/engagement/dispute_test.go` `TestResolveDisputeAuditDownNoEvent`; `edge/gateway/internal/edge/sanitize_test.go` `TestUpstreamErrorMessagesAreSanitisedAtTheEdge`; `contexts/community/engagement/internal/rpc/disputes_audit_recovery_test.go` `TestResolveDisputeSucceedsAfterAuditRecovers`; `contexts/community/engagement/internal/upstream/audit_test.go` `TestAuditWriterUpstreamErrorIsReturned`

#### Scenario: Dispute escalation: A failed update leaves no event
- **WHEN** the audit write succeeds and the status update fails
- **THEN** the call returns `INTERNAL` and it wrote 0 DisputeChanged rows; a retry on a healthy store returns OK and writes exactly 1 row
- **VERIFIED BY**: `engagement` `internal/store` `TestResolveDisputeUpdateFailureWritesNoFact`

#### Scenario: Dispute escalation: A refused ruling writes no audit event and no fact
- **WHEN** a non-admin caller is denied by ResolveDispute with a ruling
- **THEN** the response is `PERMISSION_DENIED`, 0 audit events and 0 DisputeChanged rows are written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestResolveDisputeDeniedWritesNoAuditNoFact`

#### Scenario: Dispute escalation: The fact reaches Kafka once
- **WHEN** a dispute is stored and resolved with ruling BUYER_FAVOUR while the service runs against a broker
- **THEN** `engagement.events` holds exactly 2 envelopes of type `platform.engagement.v1.DisputeChanged` for it, both keyed by the order id, OPEN with version 1 before RESOLVED, and no other envelope about the dispute
- **VERIFIED BY**: `contexts/community/engagement/internal/app/broker_test.go` `TestTheRunningServicePublishesEachFactOnceToItsTopic`; `contexts/community/engagement/internal/store/facts_pg_test.go` `TestARulingEnqueuesOneDisputeChanged`
