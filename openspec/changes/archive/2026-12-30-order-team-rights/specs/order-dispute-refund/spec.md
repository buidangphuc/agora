## MODIFIED Requirements

### Requirement: Re-approving a rejected return re-checks the returnable remainder

`ReapproveReturn` SHALL move a REJECTED return to APPROVED in one transaction that locks the order row, sums the `refund_amount` of the order's returns whose status is not REJECTED, and succeeds only when that sum plus the return's `refund_amount` does not exceed the order total. When it does not fit, the return SHALL stay REJECTED and the consumer SHALL fail the event with `ErrPermanent`, log return id, dispute id and reason, and route the record to the DLQ.

#### Scenario: Dispute refund: Rejected return that still fits is re-approved
- **WHEN** `ReapproveReturn` runs for a REJECTED return of 400000 VND on an order of 1000000 VND whose other non-rejected returns total 600000 VND
- **THEN** the return becomes APPROVED
- **VERIFIED BY**: `order` `internal/store` `TestReapproveReturnFitsBoundary`

#### Scenario: Dispute refund: Rejected return that no longer fits stays rejected
- **WHEN** `ReapproveReturn` runs for a REJECTED return of 400000 VND on an order of 1000000 VND whose other non-rejected returns total 700000 VND
- **THEN** the call returns `ErrReturnExceedsRemainder` and the return stays REJECTED
- **VERIFIED BY**: `order` `internal/store` `TestReapproveReturnExceedsRemainderStaysRejected`

#### Scenario: Dispute refund: Non-fitting return is dead-lettered for CS
- **WHEN** a BUYER_FAVOUR event names a REJECTED return that no longer fits the order's remainder
- **THEN** the handler returns an error wrapping `ErrPermanent`, the return stays REJECTED, no `ReturnRefunded` row is written, and `Run` produces the record to the DLQ topic once
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRefundNoRemainderDeadLettered`

#### Scenario: Dispute refund: Re-approval is not reachable from the status RPC
- **WHEN** a seller or a `return.decide` caller calls `UpdateReturnStatus` to APPROVED on a REJECTED return
- **THEN** the call returns `FailedPrecondition` and the return stays REJECTED
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateReturnStatusRejectedStaysTerminal`

#### Scenario: Dispute refund: Two returns cannot both be re-approved past the total
- **WHEN** two `ReapproveReturn` calls for two different REJECTED returns of the same order run concurrently and only one fits the remainder
- **THEN** exactly one returns success and the other returns `ErrReturnExceedsRemainder`
- **VERIFIED BY**: `order` `internal/store` `TestReapproveReturnConcurrentSerialised` (Postgres)
