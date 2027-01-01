## ADDED Requirements

### Requirement: Errors map through the one error table of the service

Every RPC handler SHALL return errors through `grpcx.Status` with one service `ErrorTable`. A Postgres unique violation (SQLSTATE 23505) SHALL map to `AlreadyExists`, `context.Canceled` to `Canceled` and `context.DeadlineExceeded` to `DeadlineExceeded`. An error with no table entry SHALL return `Internal` with the message "internal error" and SHALL NOT contain driver or upstream error text. A request without a principal or with an anonymous principal SHALL fail `Unauthenticated` on every RPC except `CalculateShippingFee`. The message texts that existing scenarios pin for client-visible failures SHALL be unchanged. The audit write bound is the fixed SDK 2 s; it is no longer configurable (the former `UPSTREAM_CALL_TIMEOUT_SECONDS` is removed).

#### Scenario: A unique violation maps to AlreadyExists
- **WHEN** a store call fails with a Postgres error of SQLSTATE 23505
- **THEN** the handler returns `AlreadyExists`
- **VERIFIED BY**: `order` `internal/rpc` `TestUniqueViolationMapsToAlreadyExists`

#### Scenario: Context errors keep their gRPC codes
- **WHEN** a store call returns `context.Canceled`, and another returns `context.DeadlineExceeded`
- **THEN** the handler returns `Canceled` and `DeadlineExceeded` respectively
- **VERIFIED BY**: `order` `internal/rpc` `TestContextErrorsKeepGRPCCodes`

#### Scenario: An unexpected error does not leak its cause
- **WHEN** a store call fails with the error text "pq: connection to 10.0.0.9 refused"
- **THEN** the handler returns `Internal` with the message "internal error" and the message does not contain "10.0.0.9"
- **VERIFIED BY**: `order` `internal/rpc` `TestHandlerInternalErrorsAreGenericAndDoNotLeakCause`

#### Scenario: An anonymous principal is rejected
- **WHEN** `GetCart` is called with principal id `anonymous`, and `ListBuyerOrders` is called with no principal
- **THEN** both calls fail `Unauthenticated`
- **VERIFIED BY**: `order` `internal/rpc` `TestAnonymousPrincipalUnauthenticated`

#### Scenario: A buyer cannot read another buyer's order
- **WHEN** buyer B calls `GetOrder` for an order between buyer A and seller S
- **THEN** the call fails `PermissionDenied`
- **VERIFIED BY**: `order` `internal/rpc` `TestGetOrderStrangerPermissionDenied`

## MODIFIED Requirements

### Requirement: Admin actions and the dispute refund are audited first through the SDK gate

`order` SHALL write the audit event of `ForceFailSaga`, admin `UpdateOrderStatus`, admin `DecideReturn`, `CloseCashClaim` and of a dispute-driven return change through `auditx.Gate.Do` before the change. When the audit write fails or times out after 2 seconds, the RPC SHALL return `Unavailable` with the message `audit trail unavailable`, and the order or return SHALL be unchanged. The action's own error SHALL be returned unchanged when the audit write succeeds. Seller-path calls SHALL NOT write audit events and SHALL work while audit is down. The audit event actions, target types and metadata keys of the existing requirements SHALL be unchanged.

#### Scenario: Admin force-fail with audit down is refused and changes nothing
- **WHEN** `audit` returns `Unavailable` and an admin holding `order.force_cancel` calls `ForceFailSaga` on a Pending order
- **THEN** the call fails `Unavailable` with the message "audit trail unavailable" and the order reads Pending
- **VERIFIED BY**: `order` `internal/rpc` `TestForceFailSagaAuditDownUnavailableNoChange`

#### Scenario: An audit write that hangs is bounded
- **WHEN** `audit` does not answer and an admin calls `UpdateOrderStatus` to `Shipped`
- **THEN** the call fails `Unavailable` within 3 seconds and the order is unchanged
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateOrderStatusAuditTimeoutBounded`

#### Scenario: A refused transition keeps its audit row and its own error
- **WHEN** `audit` answers and an admin calls `UpdateOrderStatus` for a transition the table forbids
- **THEN** the call fails `FailedPrecondition` and exactly one audit event exists for the order
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateOrderStatusAdminInvalidTransitionAfterAudit`, `TestShippingACancelledOrderKeepsTheAuditRow`

#### Scenario: A buyer cannot trigger an admin action
- **WHEN** a buyer calls `ForceFailSaga` on the buyer's own order
- **THEN** the call fails `PermissionDenied` (permission denied for a non-admin scope) and zero audit calls are made
- **VERIFIED BY**: `order` `internal/rpc` `TestForceFailSagaDeniedWritesNoAudit`

#### Scenario: A seller is not audited and works while audit is down
- **WHEN** `audit` returns `Unavailable` and the seller of a Paid order calls `UpdateOrderStatus` to Shipped
- **THEN** the call succeeds, the order reads Shipped and zero audit calls were made
- **VERIFIED BY**: `order` `internal/rpc` `TestUpdateOrderStatusSellerNotAudited`

### Requirement: Refusals a user can hit carry a stable reason

A refusal that a buyer or seller can cause or hit in cart, checkout, order status or return RPCs SHALL carry exactly one `google.rpc.ErrorInfo` detail with domain `order` and a stable UPPER_SNAKE_CASE reason, next to the unchanged gRPC code and message. The reasons SHALL be: `PRICE_CHANGED`, `ADDRESS_CHANGED`, `ADDRESS_NOT_FOUND`, `ADDRESS_UNAVAILABLE`, `CART_EMPTY`, `OWN_LISTING`, `OUT_OF_STOCK`, `RESERVATION_LOST`, `VOUCHER_REJECTED`, `VOUCHER_COMBINATION_INVALID`, `PROMOTION_UNAVAILABLE`, `CHECKOUT_DISABLED`, `CHECKOUT_IN_PROGRESS`, `LISTING_NOT_FOUND`, `CART_ITEM_NOT_FOUND`, `BUNDLE_NOT_FOUND`, `BUNDLE_UNAVAILABLE`, `ORDER_STATUS_NOT_ALLOWED`, `SHIP_FROM_UNKNOWN`, `ORDER_NOT_DELIVERED`, `RETURN_WINDOW_CLOSED`, `ORDER_NOT_RETURNABLE`, `NOTHING_TO_RETURN`, `REFUND_AMOUNT_INVALID` and `RETURN_STATUS_NOT_ALLOWED`. The error behind a reason is logged, so it SHALL NOT contain a user id, contact data, a listing title or a voucher code typed by the buyer.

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
- **WHEN** a seller ships a cancelled order
- **THEN** the call fails with reason `ORDER_STATUS_NOT_ALLOWED`
- **VERIFIED BY**: `order` `internal/rpc` `TestShipmentRefusalsCarryAReason`

#### Scenario: Refusal reasons: hand-over and receipt refusals name their cause
- **WHEN** the place an order is sent from is not known, or a receipt is confirmed before the parcel is delivered
- **THEN** the status carries `SHIP_FROM_UNKNOWN` or `ORDER_NOT_DELIVERED`
- **VERIFIED BY**: `order` `internal/rpc` `TestHandOverAndReceiptRefusalsCarryAReason`

#### Scenario: Refusal reasons: cart refusals name their cause
- **WHEN** a buyer adds a listing that is gone, changes a cart line that is gone, or adds a missing or unavailable bundle
- **THEN** the calls fail with reasons `LISTING_NOT_FOUND`, `CART_ITEM_NOT_FOUND`, `BUNDLE_NOT_FOUND` and `BUNDLE_UNAVAILABLE`
- **VERIFIED BY**: `order` `internal/rpc` `TestCartRefusalsCarryAReason`

#### Scenario: Refusal reasons: the log has the reason and no personal data
- **WHEN** a checkout is refused for stock on a listing whose title holds a phone number, and another because promotion is down for a voucher code that is a phone number
- **THEN** each refusal is logged once with its reason, and no log record contains the phone number or the buyer id
- **VERIFIED BY**: `order` `internal/rpc` `TestRefusalLogHasTheReasonAndNoPersonalData`

## REMOVED Requirements

### Requirement: Errors map through one gRPC error table

**Reason**: Its scenario about the anonymous exception of shipment tracking has no RPC any more.

**Migration**: Read the moves of a parcel with `GetTracking` of `logistics`.
