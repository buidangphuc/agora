## MODIFIED Requirements

### Requirement: Admin actions and the dispute refund are audited first through the SDK gate

`order` SHALL write the audit event of `ForceFailSaga`, admin `UpdateOrderStatus`, admin `DecideReturn`, `CloseCashClaim`, admin `CreateShipment` and of a dispute-driven return change through `auditx.Gate.Do` before the change. When the audit write fails or times out after 2 seconds, the RPC SHALL return `Unavailable` with the message `audit trail unavailable`, and the order, return or shipment SHALL be unchanged. The action's own error SHALL be returned unchanged when the audit write succeeds. Seller-path calls SHALL NOT write audit events and SHALL work while audit is down. The audit event actions, target types and metadata keys of the existing requirements SHALL be unchanged.

#### Scenario: Admin force-fail with audit down is refused and changes nothing
- **WHEN** `audit` returns `Unavailable` and an admin holding `order.force_cancel` calls `ForceFailSaga` on a Pending order
- **THEN** the call fails `Unavailable` with the message "audit trail unavailable" and the order reads Pending
- **VERIFIED BY**: `order` `internal/rpc` `TestForceFailSagaAuditDownUnavailableNoChange`

#### Scenario: An audit write that hangs is bounded
- **WHEN** `audit` does not answer and an admin calls `CreateShipment`
- **THEN** the call fails `Unavailable` within 3 seconds and no shipment exists
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateShipmentAuditTimeoutBounded`

#### Scenario: A refused transition keeps its audit row and its own error
- **WHEN** `audit` answers and an admin calls `UpdateOrderStatus` for a transition the table forbids
- **THEN** the call fails `FailedPrecondition` and exactly one audit event exists for the order
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateOrderStatusAdminInvalidTransitionAfterAudit`

#### Scenario: A buyer cannot trigger an admin action
- **WHEN** a buyer calls `ForceFailSaga` on the buyer's own order
- **THEN** the call fails `PermissionDenied` (permission denied for a non-admin scope) and zero audit calls are made
- **VERIFIED BY**: `order` `internal/rpc` `TestForceFailSagaDeniedWritesNoAudit`

#### Scenario: A seller is not audited and works while audit is down
- **WHEN** `audit` returns `Unavailable` and the seller of a Paid order calls `UpdateOrderStatus` to Shipped
- **THEN** the call succeeds, the order reads Shipped and zero audit calls were made
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateOrderStatusSellerNotAudited`

### Requirement: The dispute consumer retries transient errors until applied on the SDK consume loop

The `engagement.events` dispute consumer SHALL run on `consume.Consumer` with `MaxAttempts` set to `math.MaxInt32`, `MaxBackoff` 5 seconds and `MaxPollRecords` 1, and SHALL start in every ENV (the audit connection is always configured). A transient error, including an audit outage, SHALL be retried for the same record with a per-attempt delay of at most 5 seconds, SHALL NOT commit the offset meanwhile and SHALL NOT produce to the DLQ. An error wrapping `ErrPermanent` SHALL be parked on `ENGAGEMENT_EVENTS_DLQ_TOPIC` at once. The `DisputeConsumerStartDecision` function SHALL NOT exist. During an `audit` outage the consumer stalls its partition on the record being applied until audit answers (accepted behaviour; `payment.events` has its own client and group and is unaffected).

#### Scenario: An audit outage is retried without dead-lettering
- **WHEN** `audit` fails the first 12 audit writes for a BUYER_FAVOUR `DisputeResolved` event and then answers
- **THEN** zero records are produced to the DLQ, the offset is committed exactly once after the successful attempt, every retry delay is at most 5 seconds, and the return ends REFUND_DECIDED
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRunRetriesTransientWithoutDLQ`

#### Scenario: A return that no longer fits the order is parked at once
- **WHEN** a BUYER_FAVOUR event names a REJECTED return whose refund would exceed the order remainder
- **THEN** the handler runs once, the return stays REJECTED, and the DLQ receives the record
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRefundNoRemainderDeadLettered`

#### Scenario: The offset is not committed when the DLQ write fails (dispute)
- **WHEN** a dispute record fails permanently and the DLQ producer returns an error
- **THEN** the offset of that record is not committed and the same record is delivered again
- **VERIFIED BY**: `order` `internal/events` `TestDisputeNoCommitWhenDLQFails`

#### Scenario: A redelivered dispute event refunds once
- **WHEN** the same BUYER_FAVOUR event id is delivered twice for an APPROVED return of a paid order
- **THEN** the return reads REFUND_DECIDED, exactly one `ReturnRefunded` outbox row exists and one `processed_events` row exists for consumer `order.dispute`
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRedeliveryRefundsOnce`

#### Scenario: The dispute audit event names the resolving admin
- **WHEN** a BUYER_FAVOUR event with resolver id "admin-9" changes a PENDING return
- **THEN** exactly one audit event exists with action `return.dispute_refund`, actor id "admin-9", target type `return_request` and the return id, written before the return changes
- **VERIFIED BY**: `order` `internal/events` `TestDisputeRefundWritesAuditBeforeChange`

#### Scenario: No start-decision function remains
- **WHEN** the exported identifiers of `internal/app` and `internal/events` are listed
- **THEN** `DisputeConsumerStartDecision` is not among them
- **VERIFIED BY**: `order` `internal/app` `TestNoDisputeStartDecision`

### Requirement: Refusals a user can hit carry a stable reason

A refusal that a buyer or seller can cause or hit in cart, checkout, order status, shipment or return RPCs SHALL carry exactly one `google.rpc.ErrorInfo` detail with domain `order` and a stable UPPER_SNAKE_CASE reason, next to the unchanged gRPC code and message. The reasons SHALL be: `PRICE_CHANGED`, `ADDRESS_CHANGED`, `ADDRESS_NOT_FOUND`, `ADDRESS_UNAVAILABLE`, `CART_EMPTY`, `OWN_LISTING`, `OUT_OF_STOCK`, `RESERVATION_LOST`, `VOUCHER_REJECTED`, `VOUCHER_COMBINATION_INVALID`, `PROMOTION_UNAVAILABLE`, `CHECKOUT_DISABLED`, `CHECKOUT_IN_PROGRESS`, `LISTING_NOT_FOUND`, `CART_ITEM_NOT_FOUND`, `BUNDLE_NOT_FOUND`, `BUNDLE_UNAVAILABLE`, `ORDER_STATUS_NOT_ALLOWED`, `TRACKING_CODE_TAKEN`, `RETURN_WINDOW_CLOSED`, `ORDER_NOT_RETURNABLE`, `NOTHING_TO_RETURN`, `REFUND_AMOUNT_INVALID` and `RETURN_STATUS_NOT_ALLOWED`. The error behind a reason is logged, so it SHALL NOT contain a user id, contact data, a listing title or a voucher code typed by the buyer.

#### Scenario: Refusal reasons: a refused checkout names its cause
- **WHEN** `CreateOrder` or `PreviewCheckout` is refused for a changed price, a changed or missing address, an empty cart, an own listing, short stock, a lost reservation, a rejected or doubled voucher, or the kill-switch
- **THEN** the status keeps its code and message and carries the reason of that cause with domain `order`
- **VERIFIED BY**: `order` `internal/rpc` `TestCheckoutRefusalsCarryAReason`

#### Scenario: Refusal reasons: a checkout still in progress names its cause
- **WHEN** `CreateOrder` is called with the idempotency key of a checkout that has not finished
- **THEN** it fails `Aborted` with reason `CHECKOUT_IN_PROGRESS`
- **VERIFIED BY**: `order` `internal/rpc` `TestCheckoutInProgressCarriesAReason`

#### Scenario: Refusal reasons: order status and return refusals name their cause
- **WHEN** a cancel, a receipt confirmation or a seller status change is not allowed in the order's status, or a return is refused for its window, status, amount or payment
- **THEN** the status carries `ORDER_STATUS_NOT_ALLOWED`, or the reason of the return refusal, with its message unchanged
- **VERIFIED BY**: `order` `internal/rpc` `TestOrderAndReturnRefusalsCarryAReason`

#### Scenario: Refusal reasons: shipment refusals name their cause
- **WHEN** a seller ships with a tracking code that is in use, or ships a cancelled order
- **THEN** the calls fail with reasons `TRACKING_CODE_TAKEN` and `ORDER_STATUS_NOT_ALLOWED`
- **VERIFIED BY**: `order` `internal/rpc` `TestShipmentRefusalsCarryAReason`

#### Scenario: Refusal reasons: cart refusals name their cause
- **WHEN** a buyer adds a listing that is gone, changes a cart line that is gone, or adds a missing or unavailable bundle
- **THEN** the calls fail with reasons `LISTING_NOT_FOUND`, `CART_ITEM_NOT_FOUND`, `BUNDLE_NOT_FOUND` and `BUNDLE_UNAVAILABLE`
- **VERIFIED BY**: `order` `internal/rpc` `TestCartRefusalsCarryAReason`

#### Scenario: Refusal reasons: the log has the reason and no personal data
- **WHEN** a checkout is refused for stock on a listing whose title holds a phone number, and another because promotion is down for a voucher code that is a phone number
- **THEN** each refusal is logged once with its reason, and no log record contains the phone number or the buyer id
- **VERIFIED BY**: `order` `internal/rpc` `TestRefusalLogHasTheReasonAndNoPersonalData`
