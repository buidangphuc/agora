## MODIFIED Requirements

### Requirement: A buyer escalates an escalatable return to a dispute

`EngagementService.CreateDispute` SHALL accept an optional `return_id`. When it is set, after the scope, validation and order-party checks pass, the service SHALL read the return from `order` with `GetReturnRequest` as the service principal with scope `order.read`, SHALL require the return to belong to the request's `order_id` and to have `can_escalate` true, and SHALL store the dispute `OPEN` with `return_id`, claimant the buyer and defendant the order's seller. With `return_id` set, a `defendant_id` other than the order's seller SHALL be `INVALID_ARGUMENT` and SHALL NOT call `GetReturnRequest`; without `return_id` the existing `PERMISSION_DENIED` for that case is unchanged. At most one dispute per return SHALL be `OPEN` or `INVESTIGATING` at a time. When `return_id` is empty the RPC SHALL behave as before and SHALL NOT call `GetReturnRequest`. The read of the return SHALL fail closed.

#### Scenario: Dispute escalation: Buyer escalates a rejected return
- **WHEN** the buyer of order "o-1" calls CreateDispute with order_id "o-1", the order's seller as defendant, a reason and return_id "r-1", and `order` reports "r-1" REJECTED with can_escalate true for order "o-1"
- **THEN** the call returns OK with a dispute in status OPEN, return_id "r-1", claimant the buyer and defendant the seller, and `order` received exactly 1 GetReturnRequest call whose principal is `service-engagement` with scope `order.read`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeEscalatesRejectedReturn`

#### Scenario: Dispute escalation: Buyer escalates a return the seller never answered
- **WHEN** the buyer calls CreateDispute with the return_id of a PENDING return for which `order` reports can_escalate true
- **THEN** the call returns OK with a dispute in status OPEN linked to that return
- **VERIFIED BY**: platform-e2e `engagement/dispute_escalation.feature` "Dispute escalation: Buyer escalates a return the seller never answered" (q10 compose overlay shortens the seller answer time)

#### Scenario: Dispute escalation: Return that cannot be escalated is refused
- **WHEN** the buyer calls CreateDispute with the return_id of a return for which `order` reports can_escalate false
- **THEN** the call returns `FAILED_PRECONDITION` and no dispute row exists for that return
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeReturnNotEscalatable`; `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeReturnNotEscalatable`

#### Scenario: Dispute escalation: Second dispute on the same return is refused while one is open
- **WHEN** the buyer calls CreateDispute for return "r-1" while an OPEN or INVESTIGATING dispute for "r-1" exists
- **THEN** the call returns `ALREADY_EXISTS` and the number of disputes for "r-1" stays 1
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeDuplicateOpenOnReturn`; `contexts/community/engagement/internal/store/pgtest_dispute_test.go` `TestCreateDisputeRefusedWhileOpenOrInvestigating`, `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeDuplicateOpenOnReturn`

#### Scenario: Dispute escalation: Concurrent creates leave one dispute
- **WHEN** 5 CreateDispute calls for the same return_id run concurrently against the database
- **THEN** exactly 1 call returns OK, the other 4 return `ALREADY_EXISTS`, and 1 dispute row exists for the return
- **VERIFIED BY**: `engagement` `internal/store` `TestCreateDisputeUniqueOpenPerReturnConcurrent`

#### Scenario: Dispute escalation: A closed dispute lets the return be escalated again
- **WHEN** the only dispute for return "r-1" is REJECTED and the buyer calls CreateDispute for "r-1" while `order` still reports can_escalate true
- **THEN** the call returns OK with a new OPEN dispute and "r-1" has 2 dispute rows
- **VERIFIED BY**: `engagement` `internal/store` `TestCreateDisputeAfterClosedDisputeOnReturn`

#### Scenario: Dispute escalation: Unknown return or return of another order
- **WHEN** the buyer calls CreateDispute with a return_id `order` does not know, or one whose order_id differs from the request's order_id
- **THEN** each call returns `NOT_FOUND` and no dispute is stored
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeReturnNotFoundOrWrongOrder`

#### Scenario: Dispute escalation: Not the buyer of the order
- **WHEN** a user who is not the buyer of order "o-1" calls CreateDispute with order_id "o-1" and a return_id
- **THEN** the call returns `NOT_FOUND` and `order` receives 0 GetReturnRequest calls
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeReturnForeignOrderNoReturnRead`

#### Scenario: Dispute escalation: Escalation naming another defendant is invalid
- **WHEN** the buyer of order "o-1" calls CreateDispute with return_id "r-1" and a defendant_id that is not the seller of "o-1"
- **THEN** the call returns `INVALID_ARGUMENT`, no dispute is stored and `order` receives 0 GetReturnRequest calls
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeReturnWrongDefendantInvalid`

#### Scenario: Dispute escalation: Order unavailable fails closed
- **WHEN** the buyer calls CreateDispute with a return_id while `order` is down or does not answer in time
- **THEN** the call returns `UNAVAILABLE` and no dispute is stored
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeReturnUpstreamUnavailable`; `engagement` `internal/upstream` `TestGetReturn_DisputeEscalation_UpstreamFailureFailsClosed`, `TestGetReturn_DisputeEscalation_BoundedWhenOrderHangs`

#### Scenario: Dispute escalation: Dispute without return_id is unchanged
- **WHEN** the buyer calls CreateDispute with an empty return_id for their own order
- **THEN** the call returns OK with a dispute whose return_id is empty and `order` receives 0 GetReturnRequest calls
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeWithoutReturnUnchanged`

#### Scenario: Dispute escalation: Anonymous caller cannot create a dispute
- **WHEN** an anonymous caller calls CreateDispute with a return_id
- **THEN** the call returns `UNAUTHENTICATED` and `order` receives 0 calls
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeReturnAnonymousDenied`
