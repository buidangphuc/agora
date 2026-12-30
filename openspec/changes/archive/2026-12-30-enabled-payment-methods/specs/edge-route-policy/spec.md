## ADDED Requirements

### Requirement: The payment method list is open to visitors

`gateway` SHALL route `PaymentService/ListPaymentMethods` to payment for every caller, with or without a token, and SHALL forward it as a read. The procedure SHALL NOT be in the set of admin procedures.

#### Scenario: Payment methods edge: a visitor reads the list
- **WHEN** a request without a token calls `ListPaymentMethods` through the gateway
- **THEN** the gateway answers HTTP 200 with the methods that payment returned, in the same order
- **VERIFIED BY**: `gateway` `internal/edge` `TestListPaymentMethodsIsOpenToVisitors`

#### Scenario: Payment methods edge: a failed read is tried again
- **WHEN** payment answers `unavailable` to every call and the gateway may retry 2 times
- **THEN** payment receives exactly 3 `ListPaymentMethods` calls and the caller gets HTTP 503
- **VERIFIED BY**: `gateway` `internal/edge` `TestListPaymentMethodsIsRetriedAsARead`
