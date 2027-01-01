## MODIFIED Requirements

### Requirement: order calls upstream with least privilege

`order` SHALL call the voucher saga RPCs as the SERVICE principal `service-order` with exactly the scope
`promotion.reserve`, never forwarding the buyer's principal or bearer token. It SHALL call `ReserveStock`,
`CommitReservation`, `ReleaseStock` and `ReturnStock` of `ListingService` as that service principal with exactly `listing.write`,
whether the call is made inside the request of a buyer or a seller or by background compensation and sweeping. It SHALL forward the
buyer's own scopes unchanged on reads made for the buyer, without adding scopes.

#### Scenario: A buyer checkout reserves and commits stock and voucher

- **WHEN** a buyer checks out a cart with a voucher and the payment settles
- **THEN** the listing's stock decreases by the ordered quantity and the voucher is redeemed once
- **VERIFIED BY**: `contexts/ordering/order/internal/events/payment_test.go` `TestPaymentConsumer_CommitsVoucherOnSettle`

#### Scenario: A buyer checkout commits stock as the order service
- **VERIFIED BY**: `contexts/ordering/order/internal/upstream/principal_test.go` `TestStockCallsCarryServicePrincipal`; `contexts/catalog/listing/internal/rpc/server_test.go` `TestCommitReservation_RequiresServicePrincipal`; `contexts/ordering/order/internal/order/sweep_test.go` `TestSweep_NeverTouchesACompletedSaga`; `contexts/catalog/listing/internal/store/pg_reservation_test.go` `TestPG_CommittedReservationSurvivesSweep`

- **WHEN** a buyer, whose own scopes do not include `listing.write`, checks out a cart and the configured reservation TTL
  plus two sweep intervals then pass
- **THEN** the order is created and the listing's stock stays reduced by the ordered quantity

#### Scenario: Goods back: The units are returned as the order service

- **WHEN** a seller without `listing.write` answers for a return, and the sweep repeats the call
- **THEN** both calls reach `listing` as `service-order` with exactly `listing.write`, and neither carries the principal of the seller
- **VERIFIED BY**: `contexts/ordering/order/internal/upstream/principal_test.go` `TestReturnStockIsSentAsTheOrderService`
