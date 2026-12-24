## MODIFIED Requirements

### Requirement: Voucher holds of a checkout that placed no order are released durably

Before the first `BindReservation` call, `order` SHALL record the reservation ids of every voucher hold the checkout took on the saga row. A recorded hold SHALL stay recorded until a `ReleaseReservation` call for it succeeds or the checkout's orders are placed. When compensation cannot release a recorded hold, or the process stops between binding and placement, or placement ends with an unknown outcome and no order row exists, the lifecycle sweep SHALL release the recorded holds of every saga that is not completed and has no order row, and SHALL clear each hold only after its release succeeded. A sweep tick SHALL stop these calls at the first `UNAVAILABLE` or `DEADLINE_EXCEEDED` (`order-advertised-price`). A promotion answer of `released=false` for a hold already released or committed SHALL count as released.

#### Scenario: Fulfilment: A failed release at compensation is retried by the sweep
- **WHEN** a bind failure triggers compensation and `ReleaseReservation` fails for the shop hold
- **THEN** the saga row still records that hold, and the next lifecycle sweep calls `ReleaseReservation` for it and clears it once the call succeeds
- **VERIFIED BY**: `order` `internal/order` `TestSweepReleasesVoucherHoldsLeftByCompensation`

#### Scenario: Fulfilment: A checkout that stopped after binding has its holds released
- **WHEN** a saga recorded and bound its voucher holds and no order row exists for it after the stale-saga window
- **THEN** the lifecycle sweep releases every recorded hold and the saga ends compensated only after all of them are released
- **VERIFIED BY**: `order` `internal/order` `TestSweepReleasesBoundHoldsOfStaleSagaWithoutOrders`

#### Scenario: Fulfilment: A completed checkout keeps its holds
- **WHEN** a checkout placed its orders
- **THEN** no recorded hold of that saga is released by the sweep
- **VERIFIED BY**: `order` `internal/order` `TestSweepKeepsHoldsOfCompletedSaga`
