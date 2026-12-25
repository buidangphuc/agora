## ADDED Requirements

### Requirement: The payment service lists the methods it can serve

`PaymentService.ListPaymentMethods` SHALL return cash on delivery first, followed by the online methods of the active provider adapter. The live adapter SHALL name no method. The `payment-provider` fixture SHALL name `MOCK_MOMO`, `MOCK_BANK` and `MOCK_CARD`, in this order. The call SHALL need no principal and SHALL read no database and no other service.

#### Scenario: Payment methods: the fixture provider lists every mock method
- **WHEN** the service runs with `MOCK_DATA=payment-provider` and a caller without a principal calls `ListPaymentMethods`
- **THEN** the system SHALL answer `COD`, `MOCK_MOMO`, `MOCK_BANK`, `MOCK_CARD` in this order
- **VERIFIED BY**: `payment` `internal/app` `TestListPaymentMethodsFollowsTheActiveAdapter`; `payment` `internal/payment` `TestPaymentMethodsStartWithCashOnDelivery`

#### Scenario: Payment methods: without a provider only cash on delivery is listed
- **WHEN** the service runs with `MOCK_DATA` empty and a caller calls `ListPaymentMethods`
- **THEN** the system SHALL answer `COD` only
- **VERIFIED BY**: `payment` `internal/app` `TestListPaymentMethodsFollowsTheActiveAdapter`; `payment` `internal/payment` `TestPaymentMethodsStartWithCashOnDelivery`

### Requirement: A payment takes its method from the order

`CreatePayment` SHALL store the payment method that `order` reports for the order and SHALL ignore `CreatePaymentRequest.method`. When the order has no open transaction and its method is cash on delivery, is unspecified, or is not listed by the active provider adapter, `CreatePayment` SHALL fail with `FAILED_PRECONDITION` and the `ErrorInfo` reason `PAYMENT_METHOD_DISABLED`, and SHALL store nothing. The checks of the caller and of the order state SHALL come first. An existing open transaction SHALL be returned without this check.

#### Scenario: Payment methods: the order decides the method
- **WHEN** the buyer of a PENDING order with method `MOCK_MOMO` calls `CreatePayment` with method `MOCK_CARD`
- **THEN** the system SHALL store and return a transaction with method `MOCK_MOMO`
- **VERIFIED BY**: `payment` `internal/rpc` `TestCreatePaymentTakesTheMethodFromTheOrder`

#### Scenario: Payment methods: a cash-on-delivery order cannot be paid online
- **WHEN** the buyer of a PENDING order whose method is `COD`, or is unspecified, calls `CreatePayment` with method `MOCK_BANK`
- **THEN** the call fails with `failed_precondition` and reason `PAYMENT_METHOD_DISABLED`, and 0 transactions exist for the order
- **VERIFIED BY**: `payment` `internal/rpc` `TestCreatePaymentRefusesAMethodThatIsNotServed`

#### Scenario: Payment methods: a method without a provider is refused
- **WHEN** `MOCK_DATA` is empty and the buyer of a PENDING order with method `MOCK_CARD` calls `CreatePayment`
- **THEN** the call fails with `failed_precondition` and reason `PAYMENT_METHOD_DISABLED`, and 0 transactions exist for the order
- **VERIFIED BY**: `payment` `internal/rpc` `TestCreatePaymentRefusesAMethodThatIsNotServed`

#### Scenario: Payment methods: an existing transaction is still returned
- **WHEN** an order with method `MOCK_CARD` has a PENDING transaction, `MOCK_DATA` is now empty and its buyer calls `CreatePayment`
- **THEN** the system SHALL return the existing transaction and store no second one
- **VERIFIED BY**: `payment` `internal/rpc` `TestCreatePaymentReturnsAnExistingTransactionOfADisabledMethod`

#### Scenario: Payment methods: a stranger does not learn the method
- **WHEN** a user who is not the buyer calls `CreatePayment` for a PENDING cash-on-delivery order
- **THEN** the call fails with `permission_denied` and carries no reason `PAYMENT_METHOD_DISABLED`
- **VERIFIED BY**: `payment` `internal/rpc` `TestCreatePaymentRefusesAStrangerBeforeTheMethod`
