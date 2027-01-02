## MODIFIED Requirements

### Requirement: OrderService exposes ConfirmReceipt and the lifecycle enums

`OrderService` in `platform/order/v1/order.proto` SHALL gain `ConfirmReceipt(ConfirmReceiptRequest) returns (ConfirmReceiptResponse)` with `ConfirmReceiptRequest {id=1}` and `ConfirmReceiptResponse {order=1}`. The file SHALL define `enum CancelReason {UNSPECIFIED=0, CHANGED_MIND=1, WRONG_ITEM=2, DAMAGED=3, DELIVERY_DELAY=4, OTHER=5, PAYMENT_EXPIRED=6, ADMIN_FORCE_FAIL=7, SELLER_UNAVAILABLE=8, PARCEL_RETURNED=9, PARCEL_LOST=10, PARCEL_DAMAGED=11, PICKUP_FAILED=12, WRONG_ADDRESS=13}` (each value prefixed `CANCEL_REASON_`) and `enum CompletedBy {UNSPECIFIED=0, BUYER=1, SELLER=2, SYSTEM=3}` (prefixed `COMPLETED_BY_`). `CancelOrderRequest` SHALL gain `CancelReason reason_code = 3`. The comments SHALL state: `ConfirmReceipt` is buyer-of-the-order only, SHIPPED to COMPLETED, allowed while the buyer's return is PENDING or APPROVED, `PERMISSION_DENIED` for any other caller and `FAILED_PRECONDITION` for a non-SHIPPED order, with the reason `ORDER_NOT_DELIVERED` before `delivered_at`; `PAYMENT_EXPIRED`, `SELLER_UNAVAILABLE`, `PARCEL_RETURNED`, `PARCEL_LOST`, `PARCEL_DAMAGED` and `PICKUP_FAILED` are system only and `ADMIN_FORCE_FAIL` is ForceFailSaga only, so a buyer sending one of them gets `PERMISSION_DENIED`. Existing RPCs, enum values and fields SHALL NOT change.

#### Scenario: Order lifecycle contract: ConfirmReceipt RPC exists
- **WHEN** the compiled `OrderService` descriptor is inspected
- **THEN** it lists every existing RPC unchanged plus `ConfirmReceipt` with request type `ConfirmReceiptRequest` (`id`=1 string) and response type `ConfirmReceiptResponse` (`order`=1 `Order`)
- **VERIFIED BY**: Go descriptor test `contracts/platform/order/v1/lifecycle_compat_test.go` (tasks 2.1)

#### Scenario: Order lifecycle contract: Enums have fixed names and numbers
- **WHEN** the descriptor test reads `CancelReason` and `CompletedBy`
- **THEN** the values are exactly `CANCEL_REASON_UNSPECIFIED=0` through `CANCEL_REASON_WRONG_ADDRESS=13` and `COMPLETED_BY_UNSPECIFIED=0` through `COMPLETED_BY_SYSTEM=3` as listed, with no other value
- **VERIFIED BY**: `contracts/platform/order/v1/lifecycle_compat_test.go` `TestLifecycleContract_EnumsHaveFixedNamesAndNumbers`

#### Scenario: Order lifecycle contract: CancelOrderRequest carries a reason code
- **WHEN** the descriptor test reads `CancelOrderRequest`
- **THEN** `id`=1 and `reason`=2 (string) are unchanged and `reason_code`=3 has type `CancelReason`
- **VERIFIED BY**: Go descriptor test `lifecycle_compat_test.go` (tasks 2.1)

#### Scenario: Order lifecycle contract: ConfirmReceipt authz and preconditions are documented
- **WHEN** a reader opens the `ConfirmReceipt` RPC comment to learn what a caller who is not the owner (not the buyer) gets
- **THEN** it contains "buyer of the order only", "SHIPPED", "COMPLETED", "return is PENDING or APPROVED", `PERMISSION_DENIED` for any other caller and `FAILED_PRECONDITION` for a non-SHIPPED order
- **VERIFIED BY**: comment-text assertion in `lifecycle_compat_test.go` (tasks 2.1)

#### Scenario: Order lifecycle contract: System-only cancel reasons are documented as refused for buyers
- **WHEN** a reader opens the comments of `CancelOrderRequest.reason_code`, `CANCEL_REASON_PAYMENT_EXPIRED`, `CANCEL_REASON_ADMIN_FORCE_FAIL`, `CANCEL_REASON_SELLER_UNAVAILABLE` and the four parcel reasons
- **THEN** they state that a buyer sending one of them gets `PERMISSION_DENIED`, that `PAYMENT_EXPIRED`, `SELLER_UNAVAILABLE`, `PARCEL_RETURNED`, `PARCEL_LOST`, `PARCEL_DAMAGED` and `PICKUP_FAILED` are system only and `ADMIN_FORCE_FAIL` is ForceFailSaga only
- **VERIFIED BY**: `contracts/platform/order/v1/lifecycle_compat_test.go` `TestLifecycleContract_SystemOnlyCancelReasonsAreDocumentedAsRefusedForBuyers`

#### Scenario: Order lifecycle contract: Missing authz note is caught
- **WHEN** the test's comment helper runs against a fixture `ConfirmReceipt` comment lacking `PERMISSION_DENIED`
- **THEN** the helper reports failure (the test expects it), proving a missing note is caught
- **VERIFIED BY**: comment-text assertion in `lifecycle_compat_test.go` (tasks 2.1)
