## MODIFIED Requirements

### Requirement: The saga view reflects persisted state

`GetSagaState` SHALL build its steps from the order's persisted status, its reservation records and its `paid_at`, and
SHALL NOT report a step as succeeded unless it happened. Step statuses SHALL be `SUCCESS`, `PENDING`, `SKIPPED` or
`COMPENSATED`: order created and stock reserved are `SUCCESS`; payment is `PENDING` while the order is `Pending`,
`SUCCESS` once it reached `Paid` (with the `paid_at` time when recorded), and `SKIPPED` for an order cancelled before
payment; confirmation (non-cancelled orders) is `PENDING` while `Pending`, else `SUCCESS`; compensation (cancelled orders)
is `COMPENSATED` with `is_compensated` true only when every reservation of the order is released or written off, and
`PENDING` while any release awaits retry. With a written-off reservation the step SHALL NOT say that stock came back.
The payment of a delivered cash-on-delivery order is `SUCCESS` without a time. A step whose time is not recorded SHALL carry no timestamp. Each step SHALL say what happened with a `SagaStepDetail` code; `detail`, `current_step` and
`compensation_reason` SHALL never be set. Access stays buyer-or-admin.

#### Scenario: A pending order's saga view shows payment pending

- **WHEN** the buyer reads the saga view of their `Pending` order
- **THEN** the created and reserved steps are `SUCCESS`, the payment and confirmation steps are `PENDING`, and
  `is_compensated` is false
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/saga_view_test.go` `TestSagaView_PendingOrder`

#### Scenario: A paid order's saga view shows the payment time

- **WHEN** the buyer reads the saga view of an order whose online payment succeeded
- **THEN** the payment step is `SUCCESS` with a timestamp and no compensation is reported
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/saga_view_test.go` `TestSagaView_PaidOrderShowsPaymentTime`

#### Scenario: A cancelled order with released stock shows completed compensation

- **WHEN** the buyer reads the saga view of their `Pending` order after cancelling it
- **THEN** the payment step is `SKIPPED`, the compensation step is `COMPENSATED`, and `is_compensated` is true
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/saga_view_test.go` `TestSagaView_CancelledAllReleased`

#### Scenario: A cancelled order awaiting a stock release shows compensation pending

- **WHEN** the buyer reads the saga view of an order cancelled while `listing` was stopped, before it is started again
- **THEN** the compensation step is `PENDING` and `is_compensated` is false
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/saga_view_test.go` `TestSagaView_CancelledWithParkedRelease`

#### Scenario: A lost parcel ends the compensation without stock coming back
- **WHEN** the saga view of a cancelled order with a written-off reservation is read
- **THEN** compensation is `COMPENSATED` and its detail code is GOODS_WRITTEN_OFF
- **VERIFIED BY**: `contexts/ordering/order/internal/order/sagaview_test.go` `TestSagaViewShowsOnlyRecordedFacts`

#### Scenario: A delivered cash order shows the money as collected
- **WHEN** the saga view of a delivered, not completed cash-on-delivery order is read
- **THEN** payment is `SUCCESS` without a time
- **VERIFIED BY**: `contexts/ordering/order/internal/order/sagaview_test.go` `TestSagaViewShowsOnlyRecordedFacts`

#### Scenario: The saga view holds codes and no sentence
- **WHEN** the buyer reads the saga view of a pending order and again after cancelling it
- **THEN** every step has its detail code and an empty `detail`, and `current_step` and `compensation_reason` are empty
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/codes_test.go` `TestTheSagaViewIsCodes`
