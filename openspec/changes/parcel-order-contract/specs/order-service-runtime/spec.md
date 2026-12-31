## MODIFIED Requirements

### Requirement: Refusals a user can hit carry a stable reason

A refusal that a buyer or seller can cause or hit in cart, checkout, order status, shipment or return RPCs SHALL carry exactly one `google.rpc.ErrorInfo` detail with domain `order` and a stable UPPER_SNAKE_CASE reason, next to the unchanged gRPC code and message. The reasons SHALL be: `PRICE_CHANGED`, `ADDRESS_CHANGED`, `ADDRESS_NOT_FOUND`, `ADDRESS_UNAVAILABLE`, `CART_EMPTY`, `OWN_LISTING`, `OUT_OF_STOCK`, `RESERVATION_LOST`, `VOUCHER_REJECTED`, `VOUCHER_COMBINATION_INVALID`, `PROMOTION_UNAVAILABLE`, `CHECKOUT_DISABLED`, `CHECKOUT_IN_PROGRESS`, `LISTING_NOT_FOUND`, `CART_ITEM_NOT_FOUND`, `BUNDLE_NOT_FOUND`, `BUNDLE_UNAVAILABLE`, `ORDER_STATUS_NOT_ALLOWED`, `TRACKING_CODE_NOT_ACCEPTED`, `SHIP_FROM_UNKNOWN`, `ORDER_NOT_DELIVERED`, `RETURN_WINDOW_CLOSED`, `ORDER_NOT_RETURNABLE`, `NOTHING_TO_RETURN`, `REFUND_AMOUNT_INVALID` and `RETURN_STATUS_NOT_ALLOWED`. The error behind a reason is logged, so it SHALL NOT contain a user id, contact data, a listing title or a voucher code typed by the buyer.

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
- **WHEN** a typed tracking code is refused, the place an order is sent from is not known, or a receipt is confirmed before the parcel is delivered
- **THEN** the status carries `TRACKING_CODE_NOT_ACCEPTED`, `SHIP_FROM_UNKNOWN` or `ORDER_NOT_DELIVERED`
- **VERIFIED BY**: `order` `internal/rpc` `TestHandOverAndReceiptRefusalsCarryAReason`

#### Scenario: Refusal reasons: cart refusals name their cause
- **WHEN** a buyer adds a listing that is gone, changes a cart line that is gone, or adds a missing or unavailable bundle
- **THEN** the calls fail with reasons `LISTING_NOT_FOUND`, `CART_ITEM_NOT_FOUND`, `BUNDLE_NOT_FOUND` and `BUNDLE_UNAVAILABLE`
- **VERIFIED BY**: `order` `internal/rpc` `TestCartRefusalsCarryAReason`

#### Scenario: Refusal reasons: the log has the reason and no personal data
- **WHEN** a checkout is refused for stock on a listing whose title holds a phone number, and another because promotion is down for a voucher code that is a phone number
- **THEN** each refusal is logged once with its reason, and no log record contains the phone number or the buyer id
- **VERIFIED BY**: `order` `internal/rpc` `TestRefusalLogHasTheReasonAndNoPersonalData`
