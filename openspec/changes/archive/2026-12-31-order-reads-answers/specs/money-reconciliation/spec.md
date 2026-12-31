## MODIFIED Requirements

### Requirement: Only the payment service reads the money of orders

`OrderService.ListOrderMoney` SHALL answer only a service principal with scope `order.internal.read`, and SHALL carry no buyer and no address. It SHALL list every undo of an order in the order of their decision, cancels and undos without money included, with all parts, the bearer, the channel, the booking state, the version of the last answer and the state of the money, and the time of the release of the order. An answer of `payment` SHALL bring the order of its undo into the period, and the release of an order SHALL bring that order into the period, both without a change of the order.

#### Scenario: Money reconciliation: Everybody else is refused
- **WHEN** a visitor, a buyer, an admin and a service without the scope call `ListOrderMoney`
- **THEN** the visitor gets `UNAUTHENTICATED` and the others `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_money_test.go` `TestOnlyAServiceWithTheScopeReadsOrderMoney`

#### Scenario: Money reconciliation: Paging loses no order with an equal time
- **WHEN** five orders share one `updated_at` and are read two at a time
- **THEN** each order is returned once
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_money_test.go` `TestPagingLosesNoOrderWithAnEqualTime`

#### Scenario: Money reconciliation: The answer has the parts that payment compares

- **WHEN** an order with a shop discount, a platform discount, xu, a decided and an open return, a goodwill refund and a cancel is read by its id
- **THEN** it has its status, method, money, xu, seller and discounts, and its three undos with their parts and states, and nothing of the open return
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_money_test.go` `TestOrderMoneyHasThePartsThatPaymentCompares`

#### Scenario: Money reconciliation: A return brings its order into the period
- **WHEN** a refund is decided long after the last change of its order
- **THEN** the order is in the period of the return, once
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_money_test.go` `TestAReturnBringsItsOrderIntoThePeriod`

#### Scenario: Money reconciliation: A bad period is refused
- **WHEN** the call has no period and no ids, both, a reversed period, more than 200 ids, or a cursor it did not give out
- **THEN** it returns `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_money_test.go` `TestABadPeriodIsRefused`

#### Scenario: Money reconciliation: An answer brings its order into the period

- **WHEN** an undo is answered long after the last change of its order and of its return
- **THEN** the order is in the period of the answer, once, and `orders.updated_at` is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_money_test.go` `TestAnAnswerBringsItsOrderIntoThePeriod`

#### Scenario: Money reconciliation: A release brings its order into the period

- **WHEN** a completed order is released long after its last change
- **THEN** the order is in the period of the release, once, and `orders.updated_at` is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_money_test.go` `TestAReleaseBringsItsOrderIntoThePeriod`
