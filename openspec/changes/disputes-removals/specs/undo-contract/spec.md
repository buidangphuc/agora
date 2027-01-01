## MODIFIED Requirements

### Requirement: One contract tells the state of a refund

`ListOrderReturns` and the parts, deadlines and cash states of `OrderReturn` and `StaffReturnRow` SHALL be gone, their numbers and names reserved, and no reader of the contract SHALL use them. A column or another message MAY have the same name. `OrderReturn` SHALL NOT say whether a return can be disputed; its number 10 and the name `can_escalate` SHALL be reserved. `allowed_actions` of `ListOrderUndos` tells it to the buyer, and `OpenDisputeHold` decides it.

#### Scenario: Older feedback: Nothing names what went

- **WHEN** the test reads the descriptors and searches the apps, the services, the gateway, the seed and the e2e suite for the removed call and for the accessors and JSON names that no other message has
- **THEN** the call and the fields do not exist, their numbers are reserved, and a file that still names one fails the test
- **VERIFIED BY**: `contracts/platform/order/v1/older_feedback_contract_test.go` `TestTheOlderFeedbackIsGone`

#### Scenario: Dispute removals: The offer and the decision are one rule

- **WHEN** the buyer of a rejected return inside and outside the time for a dispute reads `ListOrderUndos` and then calls `CreateDispute`
- **THEN** DISPUTE is offered and the dispute is stored in the first case, and it is not offered and refused with DISPUTE_NOT_ALLOWED in the second
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_actions_pg_test.go` `TestAnActionIsOfferedExactlyWhenItIsAccepted`, `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeEscalatesRejectedReturn`
