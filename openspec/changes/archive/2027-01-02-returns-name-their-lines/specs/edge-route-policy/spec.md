## MODIFIED Requirements

### Requirement: Internal-only RPCs are not routed

`gateway` SHALL NOT route `ListingService/ReserveStock`, `ListingService/ReleaseStock`,
`ListingService/CommitReservation`, `ListingService/ReturnStock`, `VoucherService/CommitReservation`, `VoucherService/ReleaseReservation` or
`AuditService/WriteAuditEvent`. For every caller, anonymous or authenticated, they SHALL answer `unimplemented`
(HTTP 501) without contacting the upstream service. `VoucherService/ValidateAndReserve` SHALL stay routed.

#### Scenario: Internal stock and voucher saga RPCs answer 501 at the edge
- **VERIFIED BY**: `edge/gateway/internal/edge/unrouted_test.go` `TestInternalRPCsAreNotRoutedAtTheEdge`

- **WHEN** a logged-in seller calls `ReserveStock`, `ReleaseStock`, `CommitReservation` or `ReleaseReservation` through the gateway
- **THEN** each call answers HTTP 501 with code `unimplemented` and the listing's stock is unchanged

#### Scenario: Writing an audit event is not exposed at the edge
- **VERIFIED BY**: `edge/gateway/internal/edge/unrouted_test.go` `TestInternalRPCsAreNotRoutedAtTheEdge`

- **WHEN** a logged-in seller or the seeded admin calls `WriteAuditEvent` through the gateway
- **THEN** the gateway answers HTTP 501 and no audit event is stored

#### Scenario: The listing stock commit RPC answers 501 at the edge

- **WHEN** a logged-in seller, then an anonymous caller, calls `ListingService/CommitReservation` through the gateway with
  the reservation id of a buyer's live order
- **THEN** each call answers HTTP 501 with code `unimplemented` and the listing's stock is unchanged
- **VERIFIED BY**: `edge/gateway/internal/edge/unrouted_test.go` `TestInternalRPCsAreNotRoutedAtTheEdge`

#### Scenario: Goods back: Nobody returns stock through the edge

- **WHEN** a visitor and a logged-in seller call `ListingService/ReturnStock` through the gateway
- **THEN** each call answers HTTP 501 with code `unimplemented` and `listing` is not called
- **VERIFIED BY**: `edge/gateway/internal/edge/unrouted_test.go` `TestInternalRPCsAreNotRoutedAtTheEdge`

## ADDED Requirements

### Requirement: The seller's word about returned goods is routed once

`gateway` SHALL route `OrderService/RecordGoodsBack` for signed-in users as a write with one attempt. It SHALL have no gate of its own for it; `order` decides who the seller is.

#### Scenario: Goods back: The call reaches order once

- **WHEN** a visitor, a buyer and a seller call it through the gateway, and `order` answers `UNAVAILABLE` to the last one
- **THEN** `order` gets each call with the principal of the caller, its `PERMISSION_DENIED` reaches the caller unchanged, and the unavailable call was made once
- **VERIFIED BY**: `edge/gateway/internal/edge/order_undo_test.go` `TestGoodsBackReachesOrderOnce`, `edge/gateway/internal/edge/write_once_test.go` `TestOnlyRepeatableReadsAreRetriedOnUnavailable`
