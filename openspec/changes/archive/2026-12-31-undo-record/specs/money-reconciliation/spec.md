## MODIFIED Requirements

### Requirement: Only the payment service reads the money of orders

`OrderService.ListOrderMoney` SHALL answer only a service principal with scope `order.internal.read`, and SHALL carry no buyer and no address. It SHALL list the undos of returns: those paid through the provider as refunded returns with their value, those in cash with their xu and voucher part.

#### Scenario: Money reconciliation: Everybody else is refused
- **WHEN** a visitor, a buyer, an admin and a service without the scope call `ListOrderMoney`
- **THEN** the visitor gets `UNAUTHENTICATED` and the others `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_money_test.go` `TestOnlyAServiceWithTheScopeReadsOrderMoney`

#### Scenario: Money reconciliation: Paging loses no order with an equal time
- **WHEN** five orders share one `updated_at` and are read two at a time
- **THEN** each order is returned once
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_money_test.go` `TestPagingLosesNoOrderWithAnEqualTime`

#### Scenario: Money reconciliation: The answer has the parts that payment compares
- **WHEN** an order with a shop discount, a platform discount, xu and a decided and an open return is read by its id
- **THEN** it has its status, method, money, xu, seller and discounts, and only the decided return, with the value of its undo
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_money_test.go` `TestOrderMoneyHasThePartsThatPaymentCompares`

#### Scenario: Money reconciliation: A return brings its order into the period
- **WHEN** a refund is decided long after the last change of its order
- **THEN** the order is in the period of the return, once
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_money_test.go` `TestAReturnBringsItsOrderIntoThePeriod`

#### Scenario: Money reconciliation: A bad period is refused
- **WHEN** the call has no period and no ids, both, a reversed period, more than 200 ids, or a cursor it did not give out
- **THEN** it returns `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/order_money_test.go` `TestABadPeriodIsRefused`
